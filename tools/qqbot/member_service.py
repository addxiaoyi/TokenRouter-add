from __future__ import annotations

import asyncio
import logging
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Callable
from urllib.parse import quote

from .member_api import ApiError, MemberApi, number
from .member_cards import MemberCard
from .member_commands import MemberCommand, MemberCommands
from .member_reminders import ReminderBook, ReminderWorker, in_quiet_hours

# member_service.py connects account commands and opted-in private reminders to
# an AstrBot plugin's existing account binding and QQ credentials. The service
# reads the sender's account in either group or private conversations; the
# adapter uses the incoming conversation to deliver each requested report.
#
# Reminder preferences remain independent from delivery permission. The owning
# plugin explicitly starts and awaits cancellation of one polling task, while
# QQ transport reports acceptance only after receiving a message identifier.
# Website authentication is performed with the currently bound user token, and
# a token change during account reads postpones the response. Credentials and
# raw HTTP bodies remain outside logs and reminder persistence, including failed
# requests, unavailable message permissions, and cancelled plugin shutdown.

# Active message pacing spaces recipient admissions while leaving cancellation
# available during waits between private notifications.
SEND_INTERVAL = 3.1
LOG = logging.getLogger(__name__)


class QQPrivateSender:
    """QQPrivateSender sends opted-in private text and returns QQ's acceptance identifier."""

    def __init__(self, credentials: Callable, token_for: Callable, enabled: Callable,
                 quiet_for: Callable | None = None):
        """__init__ retains credential, binding, permission, and quiet-hour lookups for admission.

        Loaders are evaluated for each attempted notification. The sender rechecks the
        binding, permission, and clock after pacing and fetching QQ authorization.
        Callers without a quiet-hour provider use an empty quiet-hour preference.
        """
        self.credentials = credentials  # Current deployment credential loader.
        self.token_for = token_for  # Current private account binding lookup.
        self.enabled = enabled  # Current administrator delivery permission.
        self.quiet_for = quiet_for or (lambda qq: "")  # Current private quiet-hour preference.
        self._lock = asyncio.Lock()  # Active sender pacing serialization.
        self._last_send = 0.0  # Most recent monotonic admission time.

    async def __call__(self, qq: str, text: str) -> str:
        """__call__ sends private text after pacing and requires a valid QQ receipt.

        The caller verifies subscription, current binding, and active-message permission.
        This transport omits passive message identifiers and wakeup flags because these
        notifications use the deployment's confirmed active-message capability.

        A shared lock serializes admission across recipients. HTTP errors and responses
        without message IDs raise safe exceptions before the reminder worker advances
        delivered state. Raw platform error bodies never enter logs, and cancellation
        propagates through pacing sleep, token retrieval, and message submission.
        """
        try:
            import aiohttp
        except ImportError as error:
            raise ApiError("dependency") from error
        app_id, secret = self.credentials()
        if not app_id or not secret:
            raise ValueError("QQ 主动消息凭据尚未配置。")
        bound_token = self.token_for(qq)
        if not bound_token or not self._may_send(qq, bound_token):
            return ""
        async with self._lock:
            wait = SEND_INTERVAL - (time.monotonic() - self._last_send)
            if wait > 0:
                # Serial admission limits this sender's active traffic while
                # cancellation can still interrupt a queued private notification.
                await asyncio.sleep(wait)
            self._last_send = time.monotonic()
            timeout = aiohttp.ClientTimeout(total=15)
            async with aiohttp.ClientSession(timeout=timeout) as session:
                async with session.post("https://bots.qq.com/app/getAppAccessToken", json={
                    "appId": str(app_id), "clientSecret": secret,
                }, allow_redirects=False) as response:
                    if response.status != 200:
                        raise ApiError("http", response.status)
                    token = (await response.json()).get("access_token")
                    if not isinstance(token, str) or not token:
                        raise ApiError("shape")
                if not self._may_send(qq, bound_token):
                    return ""
                async with session.post(
                    f"https://api.sgroup.qq.com/v2/users/{quote(qq, safe='')}/messages",
                    json={"msg_type": 0, "content": text},
                    headers={"Authorization": f"QQBot {token}"}, allow_redirects=False,
                ) as response:
                    if response.status != 200:
                        raise ApiError("http", response.status)
                    receipt = (await response.json()).get("id")
                    if not isinstance(receipt, str) or not receipt:
                        raise ApiError("shape")
                    return receipt

    def _may_send(self, qq: str, bound_token: str) -> bool:
        """_may_send rechecks current ownership, administrator permission, and Shanghai quiet hours.

        Both admission points use this check because pacing and QQ authorization can
        cross a clock boundary or allow an external account binding change to finish.
        """
        return (
            self.enabled() and self.token_for(qq) == bound_token
            and not in_quiet_hours(self.quiet_for(qq), datetime.now(timezone.utc))
        )


# @project-doc docs/operations/plugin_operations.md#qq_bot_member_features
class MemberFeatures:
    """MemberFeatures owns bound account command reads and the reminder task lifecycle."""

    def __init__(self, path: str | Path, token_for: Callable, enabled: Callable,
                 credentials: Callable):
        """__init__ wires current binding and notification dependencies without starting polling.

        The existing plugin owns database location and credential access. Active sends
        remain governed by its administrator setting, independently from saved user choices.
        """
        self.token_for = token_for  # Existing bound account token lookup.
        book = ReminderBook(Path(path))
        sender = QQPrivateSender(
            credentials, token_for, enabled,
            lambda qq: (book.profile(qq) or {}).get("quiet", ""),
        )
        self.reminders = ReminderWorker(book, token_for, sender, enabled)
        # _task belongs to this service and is cleared after stop has awaited
        # cancellation, allowing AstrBot to finish unloading the plugin afterward.
        self._task: asyncio.Task[None] | None = None

    def start(self) -> None:
        """start creates one reminder poller within the plugin's running event loop.

        Repeated initialization reuses a live task. The plugin must await stop before
        discarding this service so cancellation finishes before a replacement starts polling.
        """
        if self._task is None or self._task.done():
            self._task = asyncio.create_task(self.reminders.run(), name="helstare-member-reminders")

    async def stop(self) -> None:
        """stop cancels and awaits the reminder task before plugin termination completes.

        A poller's cancellation remains an expected lifecycle event. Unexpected task
        failures remain visible in logs, and repeated shutdown calls finish without work.
        """
        if self._task is None:
            return
        self._task.cancel()
        try:
            await self._task
        except asyncio.CancelledError:
            # This task was explicitly cancelled above; consuming its completed
            # cancellation lets AstrBot finish unloading the owning plugin normally.
            pass
        except Exception as error:
            LOG.error("member reminder shutdown failed (%s)", type(error).__name__)
        self._task = None

    async def card(self, command: MemberCommand, qq: str) -> MemberCard:
        """card builds an account response under the sender's current website binding.

        Group and private commands use the sender's identity rather than the destination.
        Reminder changes first verify website identity; other reports use user-scoped
        authentication.
        A changed binding postpones the response until the user retries with its
        replacement token, preventing account information from crossing a rebinding read.
        Only verified reminders modify local preferences; every account report remains
        read-only at the website. The final check also covers reminder configuration
        that awaited a catalog lookup.
        """
        token = self.token_for(qq)
        if not token:
            raise ValueError("请先绑定网站账户，再使用个人查询。")
        api = MemberApi(token)
        if command.kind == "reminders":
            profile = await api.get("/user/profile")
            user_id = int(number(profile.get("id")))
            if user_id <= 0:
                raise ApiError("shape")
            if self.token_for(qq) != token:
                raise ValueError("账户绑定刚刚更新，请重新发送指令。")
            text = await self.reminders.configure(qq, user_id, command.args)
            card = MemberCard("提醒设置", "通知仅向本人私聊发送", tuple(text.splitlines()))
        else:
            card = await MemberCommands(api).execute(command)
        if self.token_for(qq) != token:
            raise ValueError("账户绑定刚刚更新，请重新发送指令。")
        return card
