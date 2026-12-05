from __future__ import annotations

import asyncio
import ast
import sys
import tempfile
import types
import unittest
from datetime import datetime, timezone
from pathlib import Path
from unittest.mock import AsyncMock, patch

from tools.qqbot.member_api import ApiError, MemberApi, observation, usage_window
from tools.qqbot.member_astrbot import MemberReplies
from tools.qqbot.member_cards import MemberCard
from tools.qqbot.member_commands import MemberCommands, parse_command
from tools.qqbot.member_reminders import ReminderBook, ReminderWorker, in_quiet_hours
from tools.qqbot.member_service import MemberFeatures, QQPrivateSender

# test_member_features.py exercises private account commands and reminder delivery
# with synthetic website responses. The fixtures keep QQ transport and production
# accounts outside the process while preserving account changes, missing samples,
# and successful delivery receipts as separate observable events.


class FakeApi:
    """FakeApi records account reads and returns independently controlled website responses."""

    def __init__(self, routes: dict):
        """__init__ retains synthetic responses and initializes the request history."""
        self.routes = routes  # Synthetic route response map.
        self.calls = []  # Observed path and parameters.

    async def get(self, path: str, params: dict | None = None, **kwargs):
        """get returns one fixture or raises its configured endpoint failure.

        Every read records parameters before completion so assertions can verify
        account scope without making HTTP requests or decoding authorization secrets.
        """
        self.calls.append((path, params))
        response = self.routes[path]
        if isinstance(response, Exception):
            raise response
        return response


class MemberCommandTests(unittest.IsolatedAsyncioTestCase):
    """MemberCommandTests protects private command scope, accounting, and response visibility."""

    def test_parser_and_shanghai_periods(self):
        """Explicit member commands leave ordinary chat and existing rankings available.

        Calendar windows start on Shanghai dates, including Monday and month boundaries.
        """
        self.assertIsNone(parse_command("我的排名"))
        self.assertIsNone(parse_command("状态"))
        self.assertIsNone(parse_command("我的朋友来了"))
        self.assertEqual(parse_command("/我的用量 本周").args, "本周")
        stamp = datetime(2026, 11, 29, 16, 2, tzinfo=timezone.utc)
        self.assertEqual(usage_window("本周", stamp), ("2026-11-30", "2026-11-30"))
        self.assertEqual(usage_window("本月", stamp), ("2026-11-01", "2026-11-30"))

    async def test_usage_uses_actual_debits_and_one_range(self):
        """A report distinguishes charged cost from the undiscounted catalog cost.

        The same user snapshot supplies requests, tokens, and the most used model.
        """
        api = FakeApi({"/usage/dashboard/snapshot-v2": {
            "trend": [{"requests": 8, "total_tokens": 4000,
                       "actual_cost": 0.25, "cost": 12}],
            "models": [{"model": "gpt-demo", "requests": 8}],
        }})
        reply = await MemberCommands(api).execute(parse_command("我的用量 今日"))
        self.assertIn("$0.2500", reply.text)
        self.assertIn("4,000", reply.text)
        self.assertIn("gpt-demo", reply.text)
        self.assertNotIn("$12", reply.text)
        self.assertEqual(len(api.calls), 1)
        self.assertEqual(api.calls[0][1]["timezone"], "Asia/Shanghai")

    async def test_invitation_uses_shared_experience(self):
        """Invitation progress comes from the shared account experience response.

        The report presents five XP per successful invitation and remaining Free eligibility.
        """
        api = FakeApi({"/user/experience": {
            "level": 0, "exp": 6, "checkin_exp": 1, "invite_exp": 5,
            "invite_count": 1, "streak": 1, "total": 1, "level_exp": 6,
            "level_required_exp": 7, "exp_to_next": 1, "free_unlocked": False,
            "checked_in_today": True,
        }})
        reply = await MemberCommands(api).execute(parse_command("我的邀请"))
        self.assertIn("每位成功邀请好友 5 XP", reply.text)
        self.assertIn("还差 1 XP", reply.text)
        self.assertEqual(api.calls, [("/user/experience", None)])

    async def test_error_visibility_stays_explicit_with_usage(self):
        """Disabled failure visibility remains explicit even beside a metered request.

        A usage row establishes accounting evidence and never proves HTTP success.
        """
        api = FakeApi({
            "/usage/errors": ApiError("forbidden", 403),
            "/usage": {"items": [{"request_id": "req-a", "model": "demo",
                                   "duration_ms": 1000, "actual_cost": 0.1}]},
        })
        reply = await MemberCommands(api).execute(parse_command("查请求 req-a"))
        self.assertIn("计量记录", reply.text)
        self.assertIn("失败详情", reply.text)
        self.assertNotIn("请求成功", reply.text)
        self.assertTrue(all(call[1]["request_id"] == "req-a" for call in api.calls))
        self.assertTrue(all("admin" not in call[0] for call in api.calls))

    async def test_failures_take_precedence_and_hide_upstream_secrets(self):
        """Visible failures retain their HTTP status beside any metered usage.

        Upstream diagnostics, keys, addresses, and supplied error text stay outside the report.
        """
        api = FakeApi({
            "/usage/errors": {"items": [{"request_id": "req-a", "model": "demo", "status_code": 429,
                                         "category": "rate_limit", "message": "secret-upstream-key"}]},
            "/usage": {"items": [{"request_id": "req-a", "model": "demo", "actual_cost": 0.1, "duration_ms": None}]},
        })
        reply = await MemberCommands(api).execute(parse_command("查请求 req-a"))
        self.assertIn("HTTP 429", reply.text)
        self.assertIn("降低并发", reply.text)
        self.assertNotIn("secret-upstream-key", reply.text)
        self.assertNotIn("请求成功", reply.text)
        self.assertIn("暂无测量", reply.text)

    async def test_overview_keeps_independent_failures_visible(self):
        """Independent overview failures preserve the freshly authenticated profile balance.

        Unavailable experience and lottery reads stay explicit instead of becoming zero counters.
        """
        api = FakeApi({
            "/user/profile": {"id": 77, "balance": 12.5},
            "/user/experience": ApiError("network"),
            "/subscriptions/active": [],
            "/plugins/helstare.partner/api/status": {"subscriptions": []},
            "/plugins/helstare.lottery/api/status": ApiError("network"),
        })
        with patch("tools.qqbot.member_commands.personal_rankings", return_value="用量：第 21 名") as ranking:
            reply = await MemberCommands(api).execute(parse_command("我的"))
        self.assertIn("$12.50", reply.text)
        self.assertIn("签到与等级：暂不可用", reply.text)
        self.assertIn("免费抽奖次数：暂不可用", reply.text)
        self.assertIn("第 21 名", reply.text)
        ranking.assert_called_once_with(77, "day")
        self.assertTrue(all("draw" not in path for path, _ in api.calls))

    async def test_request_alias_retains_server_resolved_account_scope(self):
        """An upstream request alias can resolve to a different canonical request identifier.

        The bot retains the server's user-scoped result and passes the original alias as a filter.
        """
        api = FakeApi({
            "/usage/errors": {"items": []},
            "/usage": {"items": [{"request_id": "canonical-a", "model": "demo",
                                   "actual_cost": 0.1, "duration_ms": 1}]},
        })
        reply = await MemberCommands(api).execute(parse_command("查请求 upstream:alias-a"))
        self.assertIn("计量记录", reply.text)
        self.assertTrue(all(params["request_id"] == "upstream:alias-a" for _, params in api.calls))

    async def test_model_group_choices_and_missing_samples(self):
        """Exact models keep separate group choices and preserve unmeasured latency.

        A fabricated unauthorized group never reaches the monitoring endpoint or its measurements.
        """
        api = FakeApi({
            "/groups/available": [
                {"id": 1, "name": "Free", "models": ["vendor/demo:x"]},
                {"id": 2, "name": "Pro", "models": ["vendor/demo:x"]},
            ],
            "/monitoring/models": {"enabled": True, "bucket_minutes": 30, "models": [{
                "group_id": 2, "model": "vendor/demo:x", "success": 0, "errors": 0,
                "success_rate": None, "avg_ttft_ms": None, "avg_tps": None, "trend": [],
            }]},
        })
        menu = await MemberCommands(api).execute(parse_command("状态 vendor/demo:x"))
        self.assertEqual(len(menu.buttons), 2)
        reply = await MemberCommands(api).execute(parse_command("状态 vendor/demo:x 分组 2"))
        self.assertIn("暂无样本", reply.text)
        self.assertNotIn("0.0%", reply.text)
        with self.assertRaises(ValueError):
            await MemberCommands(api).execute(parse_command("状态 vendor/demo:x 分组 99"))

    def test_observation_requires_fresh_ordered_samples(self):
        """Recovery detection accepts recent populated buckets and rejects stale observations.

        Null and mixed observations stay distinct from an all-success or all-error bucket.
        """
        stamp = datetime(2026, 12, 2, 4, 10, tzinfo=timezone.utc)
        healthy = {"trend": [{"time": "2026-12-02T04:00:00Z", "success": 2, "errors": 0}]}
        self.assertEqual(observation(healthy, 30, stamp)[0], "healthy")
        self.assertEqual(observation(healthy, 30, datetime(2026, 12, 3, tzinfo=timezone.utc))[0], "unknown")
        self.assertEqual(observation({"trend": []}, 30, stamp)[0], "unknown")


class ReminderTests(unittest.IsolatedAsyncioTestCase):
    """ReminderTests protects account ownership, quiet hours, and acknowledged delivery state."""

    async def asyncSetUp(self):
        """asyncSetUp creates an isolated reminder database and controlled account source."""
        self.temp = tempfile.TemporaryDirectory()
        self.book = ReminderBook(Path(self.temp.name) / "bot.db")
        self.api = FakeApi({"/user/profile": {"id": 7, "balance": 0.25}})
        self.sent = []

        async def deliver(openid, text):
            """deliver records a synthetic acknowledged private message for assertions."""
            self.sent.append((openid, text))
            return "receipt-1"

        self.worker = ReminderWorker(self.book, lambda qq: "bound-token", deliver,
                                     lambda: True, lambda token: self.api)

    async def asyncTearDown(self):
        """asyncTearDown removes only the temporary database owned by this fixture."""
        self.temp.cleanup()

    async def test_balance_receipt_dedup_rearm_and_disable(self):
        """Low balances notify once until replenishment rearms the configured condition.

        Disabling the subscription completes before another polling pass can deliver it.
        """
        await self.worker.configure("qq", 7, "余额 1")
        await self.worker.poll_once()
        await self.worker.poll_once()
        self.assertEqual(len(self.sent), 1)
        self.api.routes["/user/profile"]["balance"] = 2
        await self.worker.poll_once()
        self.api.routes["/user/profile"]["balance"] = 0.1
        await self.worker.poll_once()
        self.assertEqual(len(self.sent), 2)
        await self.worker.configure("qq", 7, "关闭全部")
        await self.worker.poll_once()
        self.assertEqual(len(self.sent), 2)

    async def test_missing_receipt_is_retried_and_rebinding_clears_rules(self):
        """Unacknowledged sends retain eligibility and changed accounts lose old subscriptions.

        A later successful receipt suppresses repeats without retaining any binding token in SQLite.
        """
        async def no_receipt(openid, text):
            """no_receipt simulates a transport response without an accepted message identifier."""
            return ""

        self.worker.send = no_receipt
        await self.worker.configure("qq", 7, "余额 1")
        await self.worker.poll_once()
        self.assertFalse(self.book.rules("qq")[0]["state"].get("notified"))
        self.api.routes["/user/profile"]["id"] = 8
        await self.worker.poll_once()
        self.assertEqual(self.book.rules("qq"), [])

    async def test_expiry_uses_real_plan_identity_and_renewal(self):
        """Expiring subscriptions notify once per recorded plan expiration and source.

        A renewed expiration becomes eligible independently while unrelated long-lived plans remain quiet.
        """
        now = datetime(2026, 12, 2, 1, tzinfo=timezone.utc)
        self.api.routes["/subscriptions/active"] = [
            {"id": 4, "plan_id": 1, "expires_at": "2026-12-03T01:00:00Z", "plan": {"name": "月卡"}},
        ]
        self.api.routes["/plugins/helstare.partner/api/status"] = {"subscriptions": [
            {"plan_id": 2, "starts_unix": 1, "expires_unix": 1900000000, "plan_name": "年卡", "status": "active"},
        ]}
        await self.worker.configure("qq", 7, "到期 3")
        await self.worker.poll_once(now)
        await self.worker.poll_once(now)
        self.assertEqual(len(self.sent), 1)
        self.assertIn("月卡", self.sent[0][1])
        self.assertNotIn("年卡", self.sent[0][1])
        self.api.routes["/subscriptions/active"][0]["expires_at"] = "2026-12-04T01:00:00Z"
        await self.worker.poll_once(now)
        self.assertEqual(len(self.sent), 2)

    async def test_model_recovery_survives_quiet_hours_and_requires_freshness(self):
        """A failed model can recover during quiet hours without losing the observation.

        Delivery waits for fresh healthy traffic after quiet hours and acknowledges that recovery once.
        """
        self.api.routes["/groups/available"] = [{"id": 2, "name": "Pro", "models": ["demo"]}]
        offer = {"group_id": 2, "model": "demo", "trend": [
            {"time": "2026-12-02T14:00:00Z", "success": 0, "errors": 2},
        ]}
        self.api.routes["/monitoring/models"] = {"enabled": True, "bucket_minutes": 30, "models": [offer]}
        await self.worker.configure("qq", 7, "模型 demo 分组 2")
        await self.worker.configure("qq", 7, "免打扰 22:00-08:00")
        await self.worker.poll_once(datetime(2026, 12, 2, 14, 10, tzinfo=timezone.utc))
        offer["trend"].append({"time": "2026-12-02T14:30:00Z", "success": 2, "errors": 0})
        await self.worker.poll_once(datetime(2026, 12, 2, 14, 40, tzinfo=timezone.utc))
        self.assertEqual(self.sent, [])
        await self.worker.poll_once(datetime(2026, 12, 3, 0, 10, tzinfo=timezone.utc))
        self.assertEqual(self.sent, [])
        offer["trend"].append({"time": "2026-12-03T00:00:00Z", "success": 3, "errors": 0})
        await self.worker.poll_once(datetime(2026, 12, 3, 0, 10, tzinfo=timezone.utc))
        await self.worker.poll_once(datetime(2026, 12, 3, 0, 11, tzinfo=timezone.utc))
        self.assertEqual(len(self.sent), 1)
        self.assertIn("模型恢复观测", self.sent[0][1])

    async def test_disabled_sender_and_repeated_settings_keep_deduplication(self):
        """Saved preferences remain inactive until administrator-enabled delivery is available.

        Repeating an unchanged setting preserves acknowledgement and prevents another low-balance notice.
        """
        self.worker.enabled = lambda: False
        text = await self.worker.configure("qq", 7, "余额 1")
        self.assertIn("确认 QQ 主动消息权限", text)
        await self.worker.poll_once()
        self.assertEqual(self.api.calls, [])
        self.worker.enabled = lambda: True
        await self.worker.poll_once()
        await self.worker.configure("qq", 7, "余额 1")
        await self.worker.poll_once()
        self.assertEqual(len(self.sent), 1)

    async def test_cancellation_waits_for_admitted_send_then_removes_rule(self):
        """Configuration removal serializes with a notification already admitted for delivery.

        Once removal returns, another polling round cannot send that former subscription again.
        """
        entered = asyncio.Event()
        release = asyncio.Event()

        async def delayed(openid, text):
            """delayed pauses an admitted synthetic send until this fixture releases it."""
            entered.set()
            await release.wait()
            return "receipt"

        self.worker.send = delayed
        await self.worker.configure("qq", 7, "余额 1")
        poll = asyncio.create_task(self.worker.poll_once())
        await entered.wait()
        remove = asyncio.create_task(self.worker.configure("qq", 7, "关闭全部"))
        await asyncio.sleep(0)
        self.assertFalse(remove.done())
        release.set()
        await asyncio.gather(poll, remove)
        self.assertEqual(self.book.rules("qq"), [])

    def test_quiet_hours_cross_midnight(self):
        """Shanghai quiet hours span midnight using local clock minutes only.

        The end minute releases pending notifications while the start minute suppresses them.
        """
        self.assertTrue(in_quiet_hours("22:00-08:00", datetime(2026, 12, 1, 15, tzinfo=timezone.utc)))
        self.assertFalse(in_quiet_hours("22:00-08:00", datetime(2026, 12, 2, 0, tzinfo=timezone.utc)))


class MemberLifecycleTests(unittest.IsolatedAsyncioTestCase):
    """MemberLifecycleTests verifies private reply binding and explicit reminder task shutdown."""

    async def test_unbound_account_stops_before_any_website_read(self):
        """An unbound sender receives binding instructions before constructing an account reader.

        No anonymous or administrative API request can substitute for the missing identity.
        """
        with tempfile.TemporaryDirectory() as directory:
            features = MemberFeatures(Path(directory) / "bot.db", lambda qq: None,
                                      lambda: False, lambda: ("", ""))
            with patch("tools.qqbot.member_service.MemberApi") as api:
                with self.assertRaisesRegex(ValueError, "先绑定"):
                    await features.card(parse_command("我的"), "qq")
                api.assert_not_called()

    async def test_rebinding_during_read_prevents_returning_old_account(self):
        """A token replacement during report reads postpones the private response.

        The completed old-account report stays inside the service instead of reaching QQ publication.
        """
        token = ["old-binding"]
        with tempfile.TemporaryDirectory() as directory:
            features = MemberFeatures(Path(directory) / "bot.db", lambda qq: token[0],
                                      lambda: False, lambda: ("", ""))

            async def read_profile(*args):
                """read_profile simulates a completed report concurrent with an external binding change."""
                token[0] = "new-binding"
                return "old private report"

            with patch("tools.qqbot.member_service.MemberCommands.execute", side_effect=read_profile):
                with self.assertRaisesRegex(ValueError, "绑定刚刚更新"):
                    await features.card(parse_command("我的"), "qq")

    async def test_shutdown_awaits_and_initialization_keeps_one_poller(self):
        """Repeated service initialization retains one poller and shutdown awaits its cancellation.

        The polling coroutine's finalizer completes before the service releases its task reference.
        """
        stopped = asyncio.Event()
        entered = asyncio.Event()

        async def poll():
            """poll exposes cancellation completion without calling any external transport."""
            entered.set()
            try:
                await asyncio.Event().wait()
            finally:
                stopped.set()

        with tempfile.TemporaryDirectory() as directory:
            features = MemberFeatures(Path(directory) / "bot.db", lambda qq: "token",
                                      lambda: False, lambda: ("", ""))
            features.reminders.run = poll
            features.start()
            task = features._task
            features.start()
            self.assertIs(features._task, task)
            await entered.wait()
            await features.stop()
            self.assertTrue(stopped.is_set())
            self.assertTrue(task.done())

    async def test_group_commands_return_before_private_lookup(self):
        """The actual group handler routes account commands to a private-chat instruction.

        Extracting the existing method avoids loading AstrBot while exercising its real early-return branch.
        """
        source = Path(__file__).resolve().parents[2] / ".codex/deploy/leaderboards-20261202/main.py"
        if not source.exists():
            self.skipTest("Local AstrBot integration source is outside this checkout")
        tree = ast.parse(source.read_text(encoding="utf-8-sig"))
        bot = next(node for node in tree.body if isinstance(node, ast.ClassDef) and node.name == "HelstareBot")
        handler = next(node for node in bot.body if isinstance(node, ast.AsyncFunctionDef) and node.name == "_handle_group")
        handler.args.args[1].annotation = None
        method = ast.Module(body=[handler], type_ignores=[])
        namespace = {"parse_member_command": parse_command, "_is_poke": lambda text: False}
        exec(compile(ast.fix_missing_locations(method), "<group-handler>", "exec"), namespace)

        class Event:
            """Event records only group identity and the resulting plain-text response."""

            def get_group_id(self):
                """get_group_id returns the fixture's synthetic QQ group identifier."""
                return "group"

            def plain_result(self, text):
                """plain_result exposes the handler response without sending a QQ message."""
                return text

        class MemberUi:
            """MemberUi captures delegated group-chat member commands without AstrBot."""

            async def reply(self, event, parsed_command, sender_id):
                """reply returns the private-chat guidance text expected for group commands."""
                return event.plain_result("请私聊使用成员功能")

        class Bot:
            """Bot supplies only the member UI adapter expected by _handle_group."""

            _member_ui = MemberUi()

        for command in ("我的", "我的用量 本月", "我的邀请", "状态 demo", "查请求 req-a", "提醒"):
            handled = [False]
            replies = [reply async for reply in namespace["_handle_group"](Bot(), Event(), command, "qq", handled)]
            self.assertTrue(handled[0])
            self.assertIn("请私聊", replies[0])


class FakeHttp:
    """FakeHttp records HTTP calls and exposes async contexts without opening sockets."""

    def __init__(self, payloads: list[tuple[int, dict]], on_json=None):
        """__init__ retains queued responses and an optional response-completion callback.

        Each fixture owns its queue. Exhausting it is an assertion failure because
        the tested client attempted an unexpected additional HTTP request.
        """
        self.payloads = list(payloads)  # Controlled status and JSON replies.
        self.calls = []  # Recorded HTTP method and arguments.
        self.on_json = on_json  # Optional response-read mutation callback.

    def module(self):
        """module exposes the minimal aiohttp surface consumed by the account clients."""
        return types.SimpleNamespace(ClientSession=lambda **kwargs: self,
                                     ClientTimeout=lambda **kwargs: None, ClientError=ConnectionError)

    async def __aenter__(self):
        """__aenter__ returns the synthetic client session without allocating network resources."""
        return self

    async def __aexit__(self, *args):
        """__aexit__ finishes the fixture session without changing exception propagation."""
        return False

    def get(self, url, **kwargs):
        """get creates a queued synthetic response and records the account read."""
        return self._response("GET", url, kwargs)

    def post(self, url, **kwargs):
        """post creates a queued synthetic response and records the message operation."""
        return self._response("POST", url, kwargs)

    def _response(self, method, url, kwargs):
        """_response consumes exactly one queued status and JSON payload for assertions."""
        self.calls.append((method, url, kwargs))
        status, payload = self.payloads.pop(0)
        callback = self.on_json

        class Response:
            """Response implements the asynchronous status and JSON shape used by aiohttp."""

            async def __aenter__(self):
                """__aenter__ returns this fixture response for the client's request context."""
                self.status = status
                return self

            async def __aexit__(self, *args):
                """__aexit__ preserves exceptions raised while interpreting the synthetic reply."""
                return False

            async def json(self, **kwargs):
                """json completes the optional concurrent mutation and returns this queued payload."""
                if callback:
                    callback()
                return payload

        return Response()


class MemberHttpTests(unittest.IsolatedAsyncioTestCase):
    """MemberHttpTests protects account envelopes, QQ receipts, and transport privacy boundaries."""

    async def test_account_scope_envelopes_and_flat_plugins(self):
        """Account reads send the bound JWT while plugin payloads keep their flat contract.

        Query punctuation remains encoded by the HTTP client and redirects stay disabled.
        """
        http = FakeHttp([(200, {"code": 0, "data": {"id": 9}}), (200, {"free_draws": 2})])
        with patch.dict(sys.modules, {"aiohttp": http.module()}):
            api = MemberApi("fixture-token")
            self.assertEqual(await api.get("/user/profile"), {"id": 9})
            self.assertEqual(await api.get("/plugin/status", flat=True), {"free_draws": 2})
        self.assertEqual(http.calls[0][2]["headers"], {"Authorization": "Bearer fixture-token"})
        self.assertFalse(http.calls[0][2]["allow_redirects"])

    async def test_account_failure_does_not_leak_http_body(self):
        """An HTTP denial preserves its status while excluding the provider's response body.

        Callers can honor visibility policy without exposing diagnostics or credentials in a reply.
        """
        http = FakeHttp([(403, {"message": "fixture-private-secret"})])
        with patch.dict(sys.modules, {"aiohttp": http.module()}):
            with self.assertRaises(ApiError) as error:
                await MemberApi("fixture-token").get("/usage/errors")
        self.assertEqual(error.exception.status, 403)
        self.assertNotIn("fixture-private-secret", str(error.exception))

    async def test_active_send_requires_message_receipt(self):
        """A successful HTTP response without a QQ message identifier remains unacknowledged.

        The active payload contains text only and carries neither passive nor wakeup identifiers.
        """
        http = FakeHttp([(200, {"access_token": "fixture-" + "authorization"}), (200, {"ok": True})])
        sender = QQPrivateSender(lambda: ("app", "secret"), lambda qq: "binding", lambda: True)
        with patch.dict(sys.modules, {"aiohttp": http.module()}):
            with self.assertRaises(ApiError):
                await sender("recipient", "notice")
        self.assertEqual(http.calls[-1][2]["json"], {"msg_type": 0, "content": "notice"})

    async def test_binding_change_during_qq_auth_prevents_message_post(self):
        """A changed account during QQ authorization cancels the pending active notification.

        Authentication may complete, but the transport checks the binding again before posting content.
        """
        binding = ["old"]

        def rebind():
            """rebind simulates a changed private account after QQ authorization completes."""
            binding[0] = "new"

        http = FakeHttp([(200, {"access_token": "fixture-" + "authorization"})], rebind)
        sender = QQPrivateSender(lambda: ("app", "secret"), lambda qq: binding[0], lambda: True)
        with patch.dict(sys.modules, {"aiohttp": http.module()}):
            self.assertEqual(await sender("recipient", "old-account-notice"), "")
        self.assertEqual(len(http.calls), 1)

    async def test_qq_receipt_is_returned_after_accepted_private_message(self):
        """The sender returns the platform message ID after an accepted private notification.

        That identifier is the worker's acknowledgement boundary and survives unchanged through the transport.
        """
        http = FakeHttp([(200, {"access_token": "fixture-" + "authorization"}),
                         (200, {"id": "fixture-message-receipt"})])
        sender = QQPrivateSender(lambda: ("app", "secret"), lambda qq: "binding", lambda: True)
        with patch.dict(sys.modules, {"aiohttp": http.module()}):
            receipt = await sender("recipient", "notice")
        self.assertEqual(receipt, "fixture-message-receipt")

    async def test_quiet_hours_are_rechecked_after_qq_authorization(self):
        """A quiet-hour change during QQ authorization suppresses the pending active message.

        The transport rereads preferences before posting rather than relying on the earlier polling decision.
        """
        quiet = [""]

        def begin_quiet():
            """begin_quiet simulates a preference change while QQ authorization is in flight."""
            quiet[0] = "22:00-08:00"

        http = FakeHttp([(200, {"access_token": "fixture-" + "authorization"})], begin_quiet)
        sender = QQPrivateSender(lambda: ("app", "secret"), lambda qq: "binding",
                                 lambda: True, lambda qq: quiet[0])
        clock = types.SimpleNamespace(now=lambda tz: datetime(2026, 12, 2, 15, tzinfo=timezone.utc))
        with patch.dict(sys.modules, {"aiohttp": http.module()}):
            with patch("tools.qqbot.member_service.datetime", clock):
                self.assertEqual(await sender("recipient", "notice"), "")
        self.assertEqual(len(http.calls), 1)


class MemberReplyTests(unittest.IsolatedAsyncioTestCase):
    """MemberReplyTests protects complete text fallback and rendering-time binding changes."""

    async def test_font_failure_preserves_full_private_report(self):
        """An unavailable font returns the entire private report as readable text.

        Rendering failure never sends a partial keyboard or delegates the service command to chat.
        """
        card = MemberCard("我的用量", "今日", ("实际消费 $1.2500",), (("刷新", "我的用量 今日"),))
        features = types.SimpleNamespace(token_for=lambda qq: "binding", card=AsyncMock(return_value=card))
        keyboard = AsyncMock()
        ui = MemberReplies(features, keyboard, lambda rows, name: {}, lambda event: "message")
        event = types.SimpleNamespace(plain_result=lambda text: text)
        with patch("tools.qqbot.member_astrbot.render_card", side_effect=OSError("font")):
            with self.assertLogs("tools.qqbot.member_astrbot", level="WARNING"):
                reply = await ui.reply(event, parse_command("我的用量 今日"), "qq")
        self.assertEqual(reply, card.text)
        keyboard.assert_not_called()

    async def test_binding_change_during_render_keeps_private_values_unpublished(self):
        """A replacement account during threaded rendering discards the completed old card.

        The response contains retry instructions and neither the old balance nor its keyboard.
        """
        binding = ["old"]
        features = types.SimpleNamespace(token_for=lambda qq: binding[0], card=AsyncMock(
            return_value=MemberCard("我的", "私聊", ("old-private-balance",))))
        keyboard = AsyncMock()
        ui = MemberReplies(features, keyboard, lambda rows, name: {}, lambda event: "message")
        event = types.SimpleNamespace(plain_result=lambda text: text)

        def render(card):
            """render simulates an account replacement while drawing the previous private report."""
            binding[0] = "new"
            return b"fixture-png"

        with patch("tools.qqbot.member_astrbot.render_card", side_effect=render):
            reply = await ui.reply(event, parse_command("我的"), "qq")
        self.assertIn("绑定刚刚更新", reply)
        self.assertNotIn("old-private-balance", reply)
        keyboard.assert_not_called()


if __name__ == "__main__":
    unittest.main()
