from __future__ import annotations

import asyncio
import re
from dataclasses import dataclass
from datetime import datetime, timezone
from typing import Any

from .leaderboards import RankingUnavailable, personal_rankings
from .member_api import ApiError, MemberApi, SHANGHAI, instant, model_offer, number, observation, rows, usage_window
from .member_cards import MemberCard

# member_commands.py builds account reports from the existing website
# APIs. Explicit command parsing leaves ordinary chat, rankings, check-in rewards,
# and lottery purchases with their existing handlers. These reports read account
# state and never issue rewards, perform purchases, or impersonate administrators.
#
# Usage counters come from one scoped report request, while overview sections
# retain independent availability because subscriptions and experience progress
# have different providers. Model names remain exact within their authorized
# groups. Request lookup preserves the distinction between a metering record,
# a visible failure, and failure details hidden by website policy, so accounting
# evidence cannot accidentally become a claim that a request succeeded.


@dataclass(frozen=True)
class MemberCommand:
    """MemberCommand identifies an explicit service command and its remaining arguments."""

    kind: str  # Selected account report category.
    args: str = ""  # Remaining user command arguments.


def parse_command(text: str) -> MemberCommand | None:
    """parse_command recognizes account report commands without consuming ordinary chat.

    An optional leading slash matches existing bot usage. Bare status and personal
    ranking commands retain their established handlers; malformed recognized arguments
    reach the selected command's usage explanation instead of a chat response.
    """
    text = text.strip().removeprefix("/").strip()
    exact = {"我的": "overview", "我的经验": "experience", "我的邀请": "invites", "提醒": "reminders"}
    if text in exact:
        return MemberCommand(exact[text])
    for prefix, kind in (("我的用量", "usage"), ("查请求", "request"), ("提醒", "reminders"), ("状态", "model")):
        if text == prefix and kind != "model":
            return MemberCommand(kind)
        if text.startswith(prefix + " "):
            return MemberCommand(kind, text[len(prefix):].strip())
    return None


def model_selection(args: str) -> tuple[str, int | None]:
    """model_selection preserves model punctuation while separating an explicit group choice.

    Group identifiers must be positive integers. A model without a group opens
    authorized choices; malformed group suffixes require a corrected explicit command.

    The final whitespace-delimited suffix owns group selection, allowing slashes,
    colons, and other model-name punctuation to survive unchanged. Permission checks
    run later against the exact returned model and group, and a malformed suffix
    returns usage text instead of a partially parsed selection.
    """
    match = re.fullmatch(r"(.+?)\s+分组\s+([1-9][0-9]*)", args)
    if match:
        return match[1].strip(), int(match[2])
    if not args or re.search(r"\s分组(?:\s|$)", args):
        raise ValueError("用法：状态 模型名 分组 分组ID")
    return args, None


async def available_offers(api: MemberApi, model: str) -> list[dict]:
    """available_offers selects exact catalog names from the account's current groups.

    Group choices come from personal scope rather than user-supplied permissions.
    Case-insensitive substring discovery returns explicit names for the next command
    and never silently substitutes one model identifier for another.
    """
    groups = rows(await api.get("/groups/available", {"include_models": "true", "scope": "personal"}))
    exact = [group for group in groups if model in (group.get("models") or [])]
    if exact:
        return exact
    names = sorted({name for group in groups for name in (group.get("models") or [])
                    if isinstance(name, str) and model.casefold() in name.casefold()})
    if names:
        # Discovery limits only the suggestion list; the next explicit command
        # retains its complete exact model identifier for permission checks.
        raise ValueError("请使用完整模型名：\n" + "\n".join(names[:12]))
    raise ValueError("当前账户的可用分组中未找到这个模型，请先发送「模型」。")


def measured(value: Any, unit: str) -> str:
    """measured formats nullable latency or throughput with its supplied measurement unit.

    Missing values produce a visible placeholder. Numeric values use two decimal
    places, preserving zero as an observed measurement in the account report.
    """
    return "暂无测量" if value is None else f"{number(value):,.2f} {unit}"


def request_advice(status: int, category: str) -> str:
    """request_advice maps user-visible failure categories to concrete troubleshooting actions."""
    lowered = category.casefold()
    if status == 402 or any(term in lowered for term in ("balance", "quota", "credit")):
        return "请检查账户余额、套餐剩余额度和密钥预算，补足后再试。"
    if status in (401, 403):
        return "请检查密钥是否有效，以及所选分组和模型的使用权限。"
    if status == 429:
        return "请降低并发和请求频率，稍后重试；持续受限时联系管理员核对限额。"
    if status in (502, 503, 504):
        return "请稍后重试或切换可用分组；持续失败时把请求 ID 交给管理员。"
    return "请核对模型名和请求参数，仍然失败时把请求 ID 交给管理员。"


class MemberCommands:
    """MemberCommands composes account reports using an already authenticated account reader."""

    def __init__(self, api: MemberApi):
        """__init__ retains the account reader used by all selected reports."""
        self.api = api  # Bound account's scoped reader.

    async def execute(self, command: MemberCommand) -> MemberCard:
        """execute builds one read-only report or raises a safe usage error.

        The transport checks the command sender's current account binding before entry.
        Reminder configuration belongs to its persistent worker and bypasses this dispatcher.
        """
        if command.kind == "usage":
            return await self._usage(command.args)
        if command.kind in ("experience", "invites"):
            return await self._experience(command.kind)
        if command.kind == "overview":
            return await self._overview()
        if command.kind == "model":
            return await self._model(command.args)
        if command.kind == "request":
            return await self._request(command.args)
        raise ValueError("请发送「我的」查看个人查询入口。")

    async def _usage(self, period: str) -> MemberCard:
        """_usage aggregates actual account charges and counters over one calendar range.

        The server applies account and owned-team visibility to the single report
        request. Empty successful collections produce zero totals, while malformed or
        unavailable collections produce an explicit error instead of a zero report.

        Actual charges and catalog cost are separate website fields. Summing only
        actual_cost keeps the card's consumption consistent with charged usage;
        model ranking uses request counts from the same response and period.
        The image labels its website scope so owned-team charges remain visible
        in the report.
        """
        start, end = usage_window(period)
        report = await self.api.get("/usage/dashboard/snapshot-v2", {
            "start_date": start, "end_date": end, "timezone": "Asia/Shanghai",
            "granularity": "day", "include_trend": "true", "include_model_stats": "true",
            "include_group_stats": "false",
        })
        trend = rows(report.get("trend"))
        models = sorted(rows(report.get("models")), key=lambda row: number(row.get("requests")), reverse=True)
        cost = sum((number(row.get("actual_cost")) for row in trend), number(0))
        requests = sum(number(row.get("requests")) for row in trend)
        tokens = sum(number(row.get("total_tokens")) for row in trend)
        lines = [f"实际消费  ${cost:,.4f}", f"请求数  {requests:,.0f}", f"Token 用量  {tokens:,.0f}", "", "最常用模型"]
        # Five model entries keep the personal card readable; report totals
        # continue to cover the complete selected range and every model.
        lines.extend(f"{index}. {row['model']}  ·  {number(row['requests']):,.0f} 次"
                     for index, row in enumerate(models[:5], 1))
        if not models:
            lines.append("暂无模型明细")
        lines.append("统计范围沿用网站当前账户及自有团队口径。")
        return MemberCard("我的用量", f"{start} 至 {end} · 北京时间", tuple(lines), (
            ("今日", "我的用量 今日"), ("本周", "我的用量 本周"), ("本月", "我的用量 本月"),
        ))

    async def _experience(self, kind: str) -> MemberCard:
        """_experience presents website-earned XP and the account's current Free eligibility.

        The server supplies every counter and level threshold. This command performs
        reads only, including repeated invitation queries and already completed daily check-ins.
        """
        progress = await self.api.get("/user/experience")
        lines = [
            f"等级  Lv.{number(progress.get('level')):,.0f}",
            f"总经验  {number(progress.get('exp')):,.0f} XP",
            f"签到贡献  {number(progress.get('checkin_exp')):,.0f} XP",
            f"邀请贡献  {number(progress.get('invite_exp')):,.0f} XP",
            f"成功邀请  {number(progress.get('invite_count')):,.0f} 人",
            "每位成功邀请好友 5 XP",
            f"连续签到  {number(progress.get('streak')):,.0f} 天",
            f"本级进度  {number(progress.get('level_exp')):,.0f} / {number(progress.get('level_required_exp')):,.0f} XP",
            f"升级还差 {number(progress.get('exp_to_next')):,.0f} XP",
        ]
        if progress.get("free_unlocked") is True:
            lines.append("Free 分组经验资格已解锁，实际可用分组以账户权限为准。")
        elif progress.get("free_unlocked") is False:
            lines.append(f"Free 分组解锁还差 {number(progress.get('exp_to_next')):,.0f} XP")
        else:
            raise ApiError("shape")
        return MemberCard("我的邀请" if kind == "invites" else "我的经验", "累计贡献 · 与网站经验页同步", tuple(lines), (
            ("签到", "签到"), ("我的邀请", "我的邀请"), ("个人总览", "我的"),
        ))

    async def _overview(self) -> MemberCard:
        """_overview combines independently available personal sections without hiding source failures.

        The profile establishes the current server-authenticated user ID before local
        personal ranks are read. Native and plugin subscriptions retain source labels
        because each API may be unavailable independently of the other account sections.

        Missing experience never becomes level zero, and a failed lottery read never
        becomes zero free draws. The overview reports those failures beside successful
        balance and subscription reads, preserving useful information without presenting
        partial upstream work as a fully successful personal account refresh.
        """
        profile = await self.api.get("/user/profile")
        user_id = int(number(profile.get("id")))
        if user_id <= 0:
            raise ApiError("shape")
        progress, native, partner, lottery = await asyncio.gather(
            self.api.get("/user/experience"), self.api.get("/subscriptions/active"),
            self.api.get("/plugins/helstare.partner/api/status", flat=True),
            self.api.get("/plugins/helstare.lottery/api/status", flat=True),
            return_exceptions=True,
        )
        lines = [f"账户余额  ${number(profile.get('balance')):,.2f}"]
        if isinstance(progress, Exception):
            lines.append("签到与等级：暂不可用")
        else:
            try:
                today = progress.get("checked_in_today")
                if not isinstance(today, bool):
                    raise ApiError("shape")
                lines.extend((f"今日签到  {'已签到' if today else '待签到'}",
                              f"等级  Lv.{number(progress.get('level')):,.0f} · {number(progress.get('exp')):,.0f} XP"))
            except (ApiError, AttributeError):
                # A malformed progress section stays visibly unavailable while
                # independently completed account sections remain useful to the user.
                lines.append("签到与等级：暂不可用")
        if isinstance(lottery, Exception):
            lines.append("免费抽奖次数：暂不可用")
        else:
            try:
                lines.append(f"免费抽奖次数  {number(lottery.get('free_draws')):,.0f}")
            except (ApiError, AttributeError):
                lines.append("免费抽奖次数：暂不可用")
        lines.extend(("", *self._plans(native, "原生套餐"), *self._plans(partner, "插件套餐")))
        try:
            ranks = await asyncio.to_thread(personal_rankings, user_id, "day")
            lines.extend(("", *ranks.splitlines()))
        except RankingUnavailable:
            # Rank publication can lag the live profile; that failure must not erase the freshly read account balance.
            lines.append("个人名次：暂不可用，等待榜单刷新。")
        return MemberCard("我的", "个人总览", tuple(lines), (
            ("签到", "签到"), ("用量", "我的用量 今日"), ("经验", "我的经验"),
            ("抽奖", "抽奖"), ("名次", "我的排名"), ("提醒", "提醒"),
        ))

    @staticmethod
    def _plans(source: Any, title: str) -> tuple[str, ...]:
        """_plans formats one subscription provider while preserving its independent availability.

        Only unexpired records are shown, using provider names and expiration dates.
        Invalid records mark that source unavailable instead of implying an empty account.
        """
        if isinstance(source, Exception):
            return (f"{title}：暂不可用",)
        try:
            plans = rows(source if title == "原生套餐" else source.get("subscriptions"))
            lines = []
            now = datetime.now(timezone.utc)
            for plan in plans:
                if title == "插件套餐" and plan.get("status") != "active":
                    continue
                expiry = instant(plan.get("expires_at") if title == "原生套餐" else plan.get("expires_unix"))
                if expiry <= now:
                    continue
                if title == "原生套餐":
                    name = (plan.get("plan") or {}).get("name") or f"套餐 {plan.get('plan_id')}"
                else:
                    name = plan.get("plan_name")
                lines.append(f"{name} · 到期 {expiry.astimezone(SHANGHAI):%Y-%m-%d %H:%M}")
            return (title, *lines) if lines else (f"{title}：暂无有效套餐",)
        except (ApiError, AttributeError):
            return (f"{title}：暂不可用",)

    async def _model(self, args: str) -> MemberCard:
        """_model reports one exact authorized model or offers explicit group choices.

        Recent state derives from website traffic buckets. Nullable latency and
        throughput remain unmeasured, and the rolling success percentage describes
        requests over twenty-four hours rather than synthetic probe uptime.
        """
        model, group_id = model_selection(args)
        groups = await available_offers(self.api, model)
        if group_id is None:
            buttons = tuple((f"分组 {group['id']}", f"状态 {model} 分组 {group['id']}") for group in groups)
            return MemberCard("选择模型分组", model, tuple(
                f"{group.get('display_name') or group['name']}：状态 {model} 分组 {group['id']}"
                for group in groups
            ), buttons)
        group = next((row for row in groups if row.get("id") == group_id), None)
        if group is None:
            raise ValueError("请从当前账户可用的模型分组中选择。")
        report, offer = await model_offer(self.api, model, group_id)
        state, stamp = observation(offer, int(number(report.get("bucket_minutes"))))
        states = {"healthy": "最近观测全部成功", "down": "最近观测全部失败", "mixed": "最近观测部分失败", "unknown": "近期暂无样本"}
        rate = "暂无样本" if offer.get("success_rate") is None else f"{number(offer['success_rate']):.1f}%"
        latest = instant(stamp).astimezone(SHANGHAI).strftime("%m-%d %H:%M") if stamp else "暂无"
        return MemberCard("模型状态", f"{model} · {group.get('display_name') or group['name']}", (
            states[state], f"最近有请求的观测桶  {latest}（北京时间）", f"24 小时请求成功率  {rate}",
            f"成功 / 失败  {number(offer.get('success')):,.0f} / {number(offer.get('errors')):,.0f}",
            f"首字延迟  {measured(offer.get('avg_ttft_ms'), 'ms')}",
            f"输出吞吐  {measured(offer.get('avg_tps'), 'Token/s')}",
            "数据来自网站请求观测；空样本时请结合实际调用确认。",
        ), (("刷新", f"状态 {model} 分组 {group_id}"), ("恢复提醒", f"提醒 模型 {model} 分组 {group_id}")))

    async def _request(self, request_id: str) -> MemberCard:
        """_request looks up metering and visible failures under the bound account.

        The request identifier is a filter rather than an authorization credential.
        Input accepts existing aliases within the gateway's byte limit; query encoding
        keeps punctuation inside that filter and never creates an extra scope selector.

        Error rows take precedence over accounting records because a failed request
        can still have measured usage. Disabled error visibility stays explicit even
        when accounting exists, and raw upstream bodies, keys, and addresses never
        enter the card. Missing results mean only that this account sees no record.
        """
        invalid_id = (
            not request_id or len(request_id.encode("utf-8")) > 128
            or any(char.isspace() or ord(char) < 32 for char in request_id)
        )
        if invalid_id:
            raise ValueError("用法：查请求 请求ID（最多 128 字节，请勿附加其他参数）")
        params = {"request_id": request_id, "page": 1, "page_size": 5}
        failures, usage = await asyncio.gather(
            self.api.get("/usage/errors", params), self.api.get("/usage", params), return_exceptions=True,
        )
        lines = []
        if isinstance(failures, ApiError) and failures.status == 403:
            lines.append("网站当前未开放失败详情查询。")
        elif isinstance(failures, Exception):
            lines.append("失败记录查询暂不可用。")
        else:
            errors = rows(failures.get("items"))
            for error in errors:
                status = int(number(error.get("status_code")))
                category = str(error.get("category") or "")
                reasons = {
                    400: "请求参数有误", 401: "身份认证失败", 402: "余额或额度不足",
                    403: "访问权限受限", 404: "模型或接口未找到", 429: "请求受到限流",
                    500: "服务处理失败", 502: "上游服务返回异常", 503: "服务暂不可用",
                    504: "上游响应超时",
                }
                reason = reasons.get(status, "请求执行失败")
                if any(term in category.casefold() for term in ("balance", "quota", "credit")):
                    reason = "余额或额度受限"
                lines.extend((f"失败记录 · HTTP {status}", f"模型  {error.get('model') or '未记录'}",
                              f"原因  {reason}", f"耗时  {measured(error.get('duration_ms'), 'ms')}",
                              request_advice(status, category)))
        if isinstance(usage, Exception):
            lines.append("计量记录查询暂不可用。")
        else:
            logs = rows(usage.get("items"))
            for log in logs:
                lines.extend(("已找到本人可见的计量记录", f"模型  {log.get('model') or '未记录'}",
                              f"耗时  {measured(log.get('duration_ms'), 'ms')}",
                              f"实际消费  ${number(log.get('actual_cost')):,.4f}"))
        if not lines:
            lines.append("没有本人可见记录。刚完成的请求请稍后再查，网络失败也可能尚未形成账户记录。")
        return MemberCard("请求排查", request_id, tuple(lines))
