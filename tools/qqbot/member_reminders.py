from __future__ import annotations

import asyncio
import json
import logging
import re
import sqlite3
from contextlib import closing, contextmanager
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Callable, Iterator

from .member_api import ApiError, MemberApi, SHANGHAI, instant, model_offer, number, observation, subscriptions
from .member_commands import available_offers, model_selection

# member_reminders.py persists opt-in private notifications and evaluates their
# current account conditions. Website tokens stay in the existing binding source;
# the database stores only subscription choices, account ownership, quiet hours,
# and the observations needed to distinguish a fresh condition from a repeat.
#
# Each subscriber has one asynchronous lock shared by configuration and delivery.
# Cancelling a subscription therefore completes after any already admitted send,
# and later polling sees the cancellation. Each poll verifies account ownership
# through the website, then rechecks the binding before transport admission. Only
# a real message identifier advances delivered state. Quiet hours and failed
# deliveries retain model failure observations until a later fresh healthy bucket
# can support a recovery notification. The deployment's permission switch controls
# active sends independently from the user's stored notification preferences.

# Polling waits between completed rounds, while help text exposes only explicit
# user-controlled subscriptions instead of enrolling accounts during plugin startup.
POLL_SECONDS = 120
LOG = logging.getLogger(__name__)
REMINDER_HELP = (
    "提醒 余额 5（余额低于 $5）\n提醒 余额 关闭\n"
    "提醒 到期 3（到期前 3 天）\n提醒 到期 关闭\n"
    "提醒 模型 完整模型名 分组 分组ID\n"
    "提醒 模型 完整模型名 分组 分组ID 关闭\n"
    "提醒 免打扰 22:00-08:00\n提醒 免打扰 关闭\n提醒 关闭全部"
)


def in_quiet_hours(quiet: str, now: datetime) -> bool:
    """in_quiet_hours checks a validated Shanghai clock interval including midnight crossings.

    An empty preference permits delivery. The start minute belongs to quiet hours
    and the end minute permits delivery, matching both daytime and overnight settings.
    """
    if not quiet:
        return False
    start, end = quiet.split("-")
    start_hour, start_minute = map(int, start.split(":"))
    end_hour, end_minute = map(int, end.split(":"))
    start_clock = start_hour * 60 + start_minute
    end_clock = end_hour * 60 + end_minute
    local = now.astimezone(SHANGHAI)
    clock = local.hour * 60 + local.minute
    return start_clock <= clock < end_clock if start_clock < end_clock else clock >= start_clock or clock < end_clock


class ReminderBook:
    """ReminderBook persists choices and acknowledged notification state without account credentials."""

    def __init__(self, path: Path):
        """__init__ creates reminder tables alongside the existing bot database.

        Table names remain separate from account binding and lottery storage. All
        connection lifetimes belong to this store and finish inside each operation.
        """
        self.path = path  # Shared bot database filesystem path.
        with self._connect() as conn:
            conn.executescript("""
                CREATE TABLE IF NOT EXISTS member_profiles (
                    qq TEXT PRIMARY KEY, user_id INTEGER NOT NULL,
                    quiet TEXT NOT NULL DEFAULT ''
                );
                CREATE TABLE IF NOT EXISTS member_rules (
                    qq TEXT NOT NULL REFERENCES member_profiles(qq) ON DELETE CASCADE,
                    kind TEXT NOT NULL, subject TEXT NOT NULL,
                    config TEXT NOT NULL, state TEXT NOT NULL DEFAULT '{}',
                    PRIMARY KEY (qq, kind, subject)
                );
            """)

    @contextmanager
    def _connect(self) -> Iterator[sqlite3.Connection]:
        """_connect owns one short SQLite transaction and closes its connection afterward.

        Foreign keys remove rules with their owner. SQLite exceptions propagate so
        callers retain delivery eligibility when a configuration or state write fails.
        """
        with closing(sqlite3.connect(self.path, timeout=10)) as conn:
            conn.row_factory = sqlite3.Row
            conn.execute("PRAGMA foreign_keys=ON")
            with conn:
                yield conn

    def owners(self) -> list[dict]:
        """owners reads only profiles having at least one active notification rule."""
        with self._connect() as conn:
            return [dict(row) for row in conn.execute(
                "SELECT * FROM member_profiles WHERE EXISTS "
                "(SELECT 1 FROM member_rules WHERE member_rules.qq=member_profiles.qq)"
            )]

    def profile(self, qq: str) -> dict | None:
        """profile returns persisted ownership and quiet hours for one private recipient."""
        with self._connect() as conn:
            row = conn.execute("SELECT * FROM member_profiles WHERE qq=?", (qq,)).fetchone()
            return dict(row) if row else None

    def own(self, qq: str, user_id: int) -> None:
        """own establishes the verified account and resets choices after an account change.

        Callers serialize subscriber operations before entry. Rules and quiet hours
        belong to one website account, so a replacement account begins without them.

        Foreign-key deletion clears the old conditions before the replacement row
        is inserted in the same SQLite transaction. An interrupted or failed write
        rolls back that transaction, keeping a partial identity replacement from
        becoming the stored account for a later polling round.
        """
        with self._connect() as conn:
            row = conn.execute("SELECT user_id FROM member_profiles WHERE qq=?", (qq,)).fetchone()
            if row and row["user_id"] != user_id:
                # Removing the old owner cascades its rules before the replacement
                # identity receives an empty preference record in this transaction.
                conn.execute("DELETE FROM member_profiles WHERE qq=?", (qq,))
            conn.execute("INSERT OR IGNORE INTO member_profiles(qq,user_id) VALUES (?,?)", (qq, user_id))

    def clear(self, qq: str) -> None:
        """clear deletes account ownership and cascades all existing private reminder choices."""
        with self._connect() as conn:
            conn.execute("DELETE FROM member_profiles WHERE qq=?", (qq,))

    def rules(self, qq: str) -> list[dict]:
        """rules returns decoded configuration and observation state for one private recipient."""
        with self._connect() as conn:
            saved = [dict(row) for row in conn.execute(
                "SELECT * FROM member_rules WHERE qq=? ORDER BY kind,subject", (qq,),
            )]
        for row in saved:
            row["config"] = json.loads(row["config"])
            row["state"] = json.loads(row["state"])
        return saved

    def put(self, qq: str, kind: str, subject: str, config: dict) -> None:
        """put saves a subscription while preserving acknowledgement for an unchanged choice.

        Callers establish ownership and serialize changes first. A changed condition
        starts fresh, while repeating the same command retains delivered notification state.
        """
        with self._connect() as conn:
            conn.execute("""
                INSERT INTO member_rules(qq,kind,subject,config) VALUES (?,?,?,?)
                ON CONFLICT(qq,kind,subject) DO UPDATE SET
                    state=CASE WHEN config=excluded.config THEN state ELSE '{}' END,
                    config=excluded.config
            """, (qq, kind, subject, json.dumps(config, ensure_ascii=False, sort_keys=True)))

    def remove(self, qq: str, kind: str, subject: str = "") -> None:
        """remove disables one condition and discards its pending notification state.

        An omitted subject selects the balance or expiry rule. Model removals use
        their exact group-and-model subject so other watched offers remain subscribed.
        """
        with self._connect() as conn:
            conn.execute("DELETE FROM member_rules WHERE qq=? AND kind=? AND subject=?", (qq, kind, subject))

    def quiet(self, qq: str, quiet: str) -> None:
        """quiet writes a validated private recipient's Shanghai quiet-hour preference."""
        with self._connect() as conn:
            conn.execute("UPDATE member_profiles SET quiet=? WHERE qq=?", (quiet, qq))

    def save_state(self, rule: dict, state: dict) -> None:
        """save_state persists observations under the caller's existing subscriber serialization lock."""
        with self._connect() as conn:
            conn.execute("UPDATE member_rules SET state=? WHERE qq=? AND kind=? AND subject=?",
                         (json.dumps(state, sort_keys=True), rule["qq"], rule["kind"], rule["subject"]))


class ReminderWorker:
    """ReminderWorker evaluates opted-in private conditions and records acknowledged QQ sends."""

    def __init__(self, book: ReminderBook, token_for: Callable, send: Callable,
                 enabled: Callable, api_factory: Callable = MemberApi):
        """__init__ accepts binding lookup, delivery, permission, and account-read dependencies.

        Delivery returns a nonempty platform message identifier after acceptance. The
        caller owns run cancellation; constructing this worker neither starts polling
        nor subscribes any account to unsolicited private notifications.
        """
        self.book = book  # Persistent choices and observations.
        self.token_for = token_for  # Existing private binding lookup.
        self.send = send  # Awaitable acknowledged private transport.
        self.enabled = enabled  # Administrator-verified active delivery switch.
        self.api_factory = api_factory  # Account reader or fixture factory.
        self._locks = {}  # Per-recipient configuration and send serialization.

    def _lock(self, qq: str) -> asyncio.Lock:
        """_lock returns the shared configuration and delivery lock for one recipient."""
        return self._locks.setdefault(qq, asyncio.Lock())

    async def configure(self, qq: str, user_id: int, args: str) -> str:
        """configure changes or lists choices for an already verified private account.

        The adapter verifies profile identity before entry. Configuration shares the
        subscriber delivery lock, so returning a successful removal also prevents any
        later polling admission of that removed condition. Choices remain stored when
        administrator-verified active delivery is disabled, with that limitation visible.
        """
        async with self._lock(qq):
            self.book.own(qq, user_id)
            if args:
                await self._configure(qq, args)
            profile = self.book.profile(qq)
            lines = ["我的提醒", "主动发送已开启" if self.enabled() else "设置已保存；管理员确认 QQ 主动消息权限并开启发送后才会通知。"]
            for rule in self.book.rules(qq):
                config = rule["config"]
                if rule["kind"] == "balance":
                    lines.append(f"余额：低于 ${config['threshold']}")
                elif rule["kind"] == "expiry":
                    lines.append(f"套餐：到期前 {config['days']} 天")
                else:
                    lines.append(f"模型恢复：{config['model']} · 分组 {config['group']}")
            lines.extend((f"免打扰：{profile['quiet'] or '关闭'}（北京时间）", "", REMINDER_HELP))
            return "\n".join(lines)

    async def _configure(self, qq: str, args: str) -> None:
        """_configure validates an explicit subscription change before writing its preference.

        Models require an exact accessible group and name. Quiet-hour clocks must
        describe a nonempty interval, and every removal discards its pending observation.
        """
        if args == "关闭全部":
            for rule in self.book.rules(qq):
                self.book.remove(qq, rule["kind"], rule["subject"])
            return
        parts = args.split()
        if len(parts) == 2 and parts[0] in ("余额", "到期"):
            kind = "balance" if parts[0] == "余额" else "expiry"
            if parts[1] == "关闭":
                self.book.remove(qq, kind)
                return
            try:
                amount = number(parts[1])
            except ApiError as error:
                raise ValueError("提醒数值请使用正数。") from error
            if amount <= 0:
                raise ValueError("提醒数值请使用正数。")
            if kind == "balance":
                self.book.put(qq, kind, "", {"threshold": str(amount)})
            else:
                if amount != int(amount) or amount > 30:
                    raise ValueError("到期提醒请填写 1 至 30 的整数天数。")
                self.book.put(qq, kind, "", {"days": int(amount)})
            return
        if len(parts) == 2 and parts[0] == "免打扰":
            quiet = "" if parts[1] == "关闭" else parts[1]
            clock = r"(?:[01][0-9]|2[0-3]):[0-5][0-9]"
            if quiet and (not re.fullmatch(f"{clock}-{clock}", quiet) or quiet[:5] == quiet[6:]):
                raise ValueError("免打扰请使用不同的起止时间，例如：提醒 免打扰 22:00-08:00")
            self.book.quiet(qq, quiet)
            return
        if args.startswith("模型 "):
            remove = args.endswith(" 关闭")
            selection = args[3:].removesuffix(" 关闭").strip()
            model, group = model_selection(selection)
            if group is None:
                raise ValueError("请先发送「状态 模型名」选择分组，再发送「提醒 模型 完整模型名 分组 分组ID」。")
            subject = f"{group}:{model}"
            if remove:
                self.book.remove(qq, "model", subject)
                return
            token = self.token_for(qq)
            if not token:
                raise ValueError("请先重新绑定网站账户。")
            groups = await available_offers(self.api_factory(token), model)
            if not any(row.get("id") == group for row in groups):
                raise ValueError("请选择当前账户有权使用的模型分组。")
            self.book.put(qq, "model", subject, {"model": model, "group": group})
            return
        raise ValueError(REMINDER_HELP)

    async def run(self) -> None:
        """run evaluates opted-in accounts periodically until the owning plugin cancels it.

        Failures in one round are logged with exception types only. Cancellation
        propagates immediately through polling, active account reads, and interval sleep.
        """
        while True:
            try:
                await self.poll_once()
            except Exception as error:
                LOG.error("member reminder round failed (%s)", type(error).__name__)
            await asyncio.sleep(POLL_SECONDS)

    async def poll_once(self, now: datetime | None = None) -> None:
        """poll_once verifies active recipients and evaluates their current website conditions.

        Delivery remains disabled until the deployment confirms QQ permission. Each
        account failure is isolated, and changed or removed bindings discard the old
        account's rules before a private reminder can be considered for sending.
        """
        if not self.enabled():
            return
        for owner in self.book.owners():
            try:
                async with self._lock(owner["qq"]):
                    await self._poll_owner(owner["qq"], now or datetime.now(timezone.utc))
            except Exception as error:
                LOG.warning("member reminder account read failed (%s)", type(error).__name__)

    async def _poll_owner(self, qq: str, now: datetime) -> None:
        """_poll_owner checks ownership, quiet hours, and receipts under one subscriber lock.

        The website profile is authoritative for the current token. Token rotation
        during reads postpones delivery to another round, while an account change
        clears the previous account's subscription conditions and pending observations.

        Observation writes happen before delivery so quiet hours retain the facts
        needed for later recovery. Delivered state is committed only after a nonempty
        message receipt, allowing an unaccepted send to remain eligible. A process
        interruption after remote acceptance can still repeat a notification because
        SQLite and QQ do not share a transaction or idempotency guarantee.
        """
        owner = self.book.profile(qq)
        if owner is None:
            return
        token = self.token_for(qq)
        if not token:
            self.book.clear(qq)
            return
        api = self.api_factory(token)
        profile = await api.get("/user/profile")
        if number(profile.get("id")) != owner["user_id"]:
            self.book.clear(qq)
            return
        quiet = in_quiet_hours(owner["quiet"], now)
        for rule in self.book.rules(qq):
            try:
                observed, delivered, text = await self._candidate(rule, api, profile, now)
                self.book.save_state(rule, observed)
                if quiet or not text:
                    continue
                if not self.enabled() or self.token_for(qq) != token:
                    return
                receipt = await self.send(qq, text + "\n发送「提醒」可管理订阅与免打扰。")
                if isinstance(receipt, str) and receipt:
                    # Remote acceptance precedes the delivered write; failed or
                    # unacknowledged sends keep their previous eligibility for another round.
                    self.book.save_state(rule, delivered)
            except Exception as error:
                LOG.warning("member reminder condition failed (%s)", type(error).__name__)

    async def _candidate(self, rule: dict, api: MemberApi, profile: dict,
                         now: datetime) -> tuple[dict, dict, str]:
        """_candidate derives observed state, acknowledged state, and an eligible notification.

        Balance conditions rearm at or above their configured boundary. Expirations
        identify the specific source, subscription, and expiration so renewing a plan
        can notify again. Model recovery requires a later all-success bucket after
        an observed all-failure bucket; mixed or absent traffic cannot establish it.

        Observed state survives quiet hours and failed sends. The separate delivered
        state clears eligibility only after the transport accepts the private message,
        so a delayed recovery can still notify when fresh healthy traffic resumes.
        """
        state = dict(rule["state"])
        config = rule["config"]
        if rule["kind"] == "balance":
            balance = number(profile.get("balance"))
            if balance >= number(config["threshold"]):
                return {}, {}, ""
            text = "" if state.get("notified") else f"余额提醒：当前余额 ${balance:,.2f}，低于设置的 ${config['threshold']}。"
            return state, {"notified": True}, text
        if rule["kind"] == "expiry":
            plans = await subscriptions(api)
            active = [plan for plan in plans if instant(plan["expires"]) > now]
            live_keys = {plan["key"] for plan in active}
            seen = set(state.get("sent", [])) & live_keys
            due = [plan for plan in active if plan["key"] not in seen and
                   instant(plan["expires"]) - now <= timedelta(days=config["days"])]
            text = "\n".join(
                f"套餐到期提醒：{plan['name']} · "
                f"{instant(plan['expires']).astimezone(SHANGHAI):%Y-%m-%d %H:%M}（北京时间）"
                for plan in due
            )
            return {"sent": sorted(seen)}, {"sent": sorted(seen | {plan["key"] for plan in due})}, text
        report, offer = await model_offer(api, config["model"], config["group"])
        status, stamp = observation(offer, int(number(report.get("bucket_minutes"))), now)
        if status == "down":
            state = {"down": stamp}
        down = state.get("down")
        if status == "healthy" and down and instant(stamp) > instant(down):
            text = f"模型恢复观测：{config['model']} · 分组 {config['group']}\n新的请求观测桶全部成功，建议先少量调用确认。"
            return state, {}, text
        return state, state, ""
