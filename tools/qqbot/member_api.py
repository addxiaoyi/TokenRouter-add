from __future__ import annotations

import asyncio
from datetime import datetime, timedelta, timezone
from decimal import Decimal, InvalidOperation
from typing import Any

# member_api.py reads account-scoped website APIs and interprets observation
# windows for private bot features. Every request uses the existing bound user
# token, so website authentication and group permissions remain authoritative.
# HTTP failures expose a small public error vocabulary rather than response
# bodies containing upstream diagnostics or personal account details.
#
# Calendar reports share Shanghai dates and aggregate actual charged amounts.
# Monitoring keeps missing samples distinct from observed failures, and recovery
# detection requires an ordered, recent bucket containing successful requests.
# The measured state describes website traffic rather than a synthetic probe;
# consumers retain that distinction when composing cards and model reminders.

# Account reports and HTTP calls share explicit timezone and bounded timeout settings.
SHANGHAI = timezone(timedelta(hours=8), "Asia/Shanghai")
API_ROOT = "https://api.star-mc.top/api/v1"
HTTP_TIMEOUT = 15


class ApiError(RuntimeError):
    """ApiError carries a safe public message and optional HTTP status."""

    def __init__(self, reason: str, status: int = 0):
        """__init__ selects a public explanation without retaining response bodies.

        Status remains available for permission-sensitive callers. Unexpected response shapes
        and transport failures use status zero unless an HTTP response was received.
        """
        messages = {
            "forbidden": "账户暂无权限查看这项数据。",
            "auth": "绑定凭证已失效，请重新绑定网站账户。",
            "network": "网站连接暂不可用，请稍后再试。",
            "shape": "网站返回的数据不完整，请稍后再试。",
            "dependency": "机器人缺少 HTTP 组件，请联系管理员。",
        }
        super().__init__(messages.get(reason, f"网站接口暂不可用（HTTP {status}）。"))
        self.status = status  # Received HTTP response status.


class MemberApi:
    """MemberApi reads website resources using one bound account's token."""

    def __init__(self, token: str, base: str = API_ROOT):
        """__init__ retains the existing token for account-scoped HTTP reads.

        The deployment may supply a trusted loopback base. Command arguments never
        control the host, authentication header, or account identity used here.
        """
        self._token = token  # Existing in-memory account credential.
        self._base = base.rstrip("/")  # Trusted deployment API root.

    async def get(self, path: str, params: dict | None = None, *, flat: bool = False) -> Any:
        """get reads one website resource and unwraps its documented envelope.

        Plugin flat responses require an explicit flag. Cancellation propagates to
        the caller, while network and decoding errors become safe public failures.
        """
        try:
            import aiohttp
        except ImportError as error:
            raise ApiError("dependency") from error
        try:
            async with aiohttp.ClientSession(timeout=aiohttp.ClientTimeout(total=HTTP_TIMEOUT)) as session:
                async with session.get(
                    self._base + path, params=params,
                    headers={"Authorization": f"Bearer {self._token}"},
                    allow_redirects=False,
                ) as response:
                    if response.status == 401:
                        raise ApiError("auth", 401)
                    if response.status == 403:
                        raise ApiError("forbidden", 403)
                    if response.status != 200:
                        raise ApiError("http", response.status)
                    payload = await response.json(content_type=None)
        except (aiohttp.ClientError, asyncio.TimeoutError, ValueError) as error:
            raise ApiError("network") from error
        if not isinstance(payload, dict):
            raise ApiError("shape")
        if flat:
            if payload.get("error") or payload.get("ok") is False:
                raise ApiError("shape")
            return payload
        if payload.get("code") != 0 or "data" not in payload:
            raise ApiError("shape")
        return payload["data"]


def number(value: Any) -> Decimal:
    """number converts finite server counters and decimal money into exact decimals.

    Missing values and booleans indicate incompatible API responses. Callers choose
    explicit display placeholders for genuinely nullable measurements before calling this function.
    """
    try:
        parsed = Decimal(str(value))
    except InvalidOperation as error:
        raise ApiError("shape") from error
    if isinstance(value, bool) or not parsed.is_finite():
        raise ApiError("shape")
    return parsed


def rows(value: Any) -> list[dict]:
    """rows validates an API collection before any empty-state presentation occurs.

    Only an actual list represents a successful collection, including empty results.
    Missing, null, and malformed collections raise an explicit response-shape failure.
    """
    if not isinstance(value, list) or any(not isinstance(row, dict) for row in value):
        raise ApiError("shape")
    return value


def instant(value: Any) -> datetime:
    """instant parses timezone-qualified API timestamps and Unix seconds consistently.

    Naive timestamps and malformed numbers raise a response-shape failure. Returned
    instants are normalized to UTC before callers compare observations or expirations.
    """
    try:
        if isinstance(value, (int, float)) and not isinstance(value, bool):
            return datetime.fromtimestamp(value, timezone.utc)
        stamp = datetime.fromisoformat(str(value).replace("Z", "+00:00"))
        if stamp.tzinfo is not None:
            return stamp.astimezone(timezone.utc)
    except (ValueError, OverflowError, OSError):
        pass
    raise ApiError("shape")


def usage_window(period: str, now: datetime | None = None) -> tuple[str, str]:
    """usage_window returns inclusive Shanghai dates for a personal usage report.

    Today's report is the default, weeks begin Monday, and monthly reports begin
    on the first local calendar date. Unsupported periods require a corrected command.
    """
    day = (now or datetime.now(timezone.utc)).astimezone(SHANGHAI).date()
    if period in ("", "今日", "今天"):
        start = day
    elif period == "本周":
        start = day - timedelta(days=day.weekday())
    elif period == "本月":
        start = day.replace(day=1)
    else:
        raise ValueError("用法：我的用量 今日／本周／本月")
    return start.isoformat(), day.isoformat()


def observation(model: dict, minutes: int, now: datetime | None = None) -> tuple[str, str]:
    """observation classifies the latest populated, recent monitoring bucket.

    Callers supply the server's bucket duration and one exact authorized model
    response. Empty and stale observations remain unknown, while a bucket with
    both successes and errors remains mixed instead of claiming model recovery.

    A two-bucket freshness window allows the previous aligned interval to finish
    without treating yesterday's traffic as current service health. The returned
    UTC timestamp orders failure and recovery across polling rounds; callers must
    require a later healthy bucket before notifying a previously failed model.
    """
    now = now or datetime.now(timezone.utc)
    if minutes <= 0:
        raise ApiError("shape")
    samples = [point for point in rows(model.get("trend"))
               if number(point.get("success")) + number(point.get("errors")) > 0]
    if not samples:
        return "unknown", ""
    latest = max(samples, key=lambda point: instant(point.get("time")))
    stamp = instant(latest["time"])
    # Aligned daily buckets permit the previous completed interval while older
    # observations remain unavailable for current health and recovery decisions.
    if stamp > now or now - stamp > timedelta(minutes=minutes * 2):
        return "unknown", stamp.isoformat()
    success = number(latest["success"])
    errors = number(latest["errors"])
    state = "mixed" if success and errors else "healthy" if success else "down"
    return state, stamp.isoformat()


async def model_offer(api: MemberApi, model: str, group: int) -> tuple[dict, dict]:
    """model_offer reads one exact model offer through current account permissions.

    The endpoint rechecks group access. Missing or disabled monitoring remains an
    explicit unavailable result instead of supplying zero rates or healthy status.
    """
    report = await api.get("/monitoring/models", {"offer": f"{group}:{model}"})
    if not isinstance(report, dict) or report.get("enabled") is not True:
        raise ValueError("模型请求观测暂未开启。")
    offers = rows(report.get("models"))
    offer = next((row for row in offers if row.get("group_id") == group and row.get("model") == model), None)
    if offer is None:
        raise ValueError("当前账户暂无这个分组模型的观测数据。")
    return report, offer


async def subscriptions(api: MemberApi) -> list[dict]:
    """subscriptions combines native and partner expirations for reminder evaluation.

    Both sources must complete successfully. Source-prefixed identifiers distinguish
    matching plan numbers, and partial read failures preserve existing notification state.
    """
    native, partner = await asyncio.gather(
        api.get("/subscriptions/active"),
        api.get("/plugins/helstare.partner/api/status", flat=True),
    )
    plans = [{"key": f"native:{row['id']}:{row['expires_at']}",
              "name": (row.get("plan") or {}).get("name") or f"套餐 {row['plan_id']}",
              "expires": row["expires_at"]} for row in rows(native)]
    for row in rows(partner.get("subscriptions")):
        if row.get("status") != "active":
            continue
        plans.append({"key": f"partner:{row['plan_id']}:{row['starts_unix']}:{row['expires_unix']}",
                      "name": row["plan_name"], "expires": row["expires_unix"]})
    return plans
