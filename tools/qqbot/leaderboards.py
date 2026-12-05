from __future__ import annotations

import io
import json
import re
import time
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
from math import isqrt
from pathlib import Path
from typing import Any, Mapping

# leaderboards.py converts public ranking counters into Chinese PNG replies for
# the QQ bot. Usage rankings retain the site's configured ordering and visible
# metrics, while community rankings receive already aggregated invitation,
# settled lottery, and account experience totals from the server exporter.
# Rendering consumes the same published document for all five choices.
#
# The exporter publishes complete documents through a file rename. Readers
# reject old documents and surface individual collection failures, so an older
# successful collection cannot acquire a newer timestamp after an API failure.
# The renderer receives public labels only and truncates them by measured pixel
# width, keeping long model names separate from the numeric result column.

# Commands carry the selected category explicitly so concurrent group members
# can use the keyboard without sharing a mutable conversation selection.
MENU_TEXT = (
    "请选择要看的排行榜：\n"
    "1. 用户用量\n2. 模型调用\n3. 用户邀请\n4. 抽奖幸运儿\n5. 等级 XP\n"
    "发送「排名1」至「排名5」查看本月/累计榜。\n"
    "用量、模型支持今日/本周/本月，例如「排名1 本周」。\n"
    "发送「我的排名」查询自己的四类用户榜名次。"
)
BUTTON_ROWS = (
    (("用户用量", "排名1"), ("模型调用", "排名2")),
    (("用户邀请", "排名3"), ("抽奖幸运儿", "排名4")),
    (("等级 XP", "排名5"), ("我的排名", "我的排名")),
    (("今日用量", "排名1 今日"), ("本周用量", "排名1 本周"), ("本月用量", "排名1 本月")),
    (("今日模型", "排名2 今日"), ("本周模型", "排名2 本周"), ("本月模型", "排名2 本月")),
)
KINDS = ("usage", "models", "invites", "lottery", "xp")
# Period names travel in each command, keeping simultaneous senders' selections independent.
PERIODS = {"今日": "day", "今天": "day", "本周": "week", "本月": "month"}
ALIASES = {
    "1": "usage",
    "用量": "usage",
    "用户用量": "usage",
    "2": "models",
    "模型": "models",
    "模型调用": "models",
    "模型被调用": "models",
    "3": "invites",
    "邀请": "invites",
    "用户邀请": "invites",
    "4": "lottery",
    "抽奖": "lottery",
    "幸运儿": "lottery",
    "抽奖幸运儿": "lottery",
    "5": "xp",
    "等级": "xp",
    "经验": "xp",
    "xp": "xp",
    "等级xp": "xp",
}

# Snapshot lifetime bounds the minute-based exporter delay visible to bot users;
# both commands and rendered footers use Shanghai calendar dates.
TOP_COUNT = 10
MAX_AGE_SECONDS = 180
SHANGHAI = timezone(timedelta(hours=8), "Asia/Shanghai")
SNAPSHOT_PATH = Path("/shared/leaderboards.json")
FONT_PATH = Path("/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc")
BOLD_FONT_PATH = Path("/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc")


class RankingUnavailable(RuntimeError):
    """RankingUnavailable carries an explanation suitable for the bot's reply."""


@dataclass(frozen=True)
class RankRow:
    """RankRow contains one public identity and its formatted ranking counters."""

    label: str  # Public account/model label.
    value: str  # Primary formatted counter.
    detail: str  # Secondary visible counters.
    user_id: int = 0  # Internal account lookup identity.
    rank: int = 0  # Position before top-ten truncation.


@dataclass(frozen=True)
class Ranking:
    """Ranking describes ordered counters before publication selects its public leaders."""

    title: str  # Chinese ranking title.
    period: str  # Covered calendar period.
    metric: str  # Primary column heading.
    note: str  # Ranking policy explanation.
    rows: tuple[RankRow, ...]  # Public ordered entries.


def rank_command(text: str) -> str | None:
    """rank_command resolves menu commands and explicit category choices for replies.

    Unrelated messages return None and continue through the bot's normal route.
    Unknown ranking choices reopen the menu, and bare digits remain ordinary chat.
    """
    command = re.sub(r"\s+", "", text.strip().lstrip("/")).lower()
    selected = ""
    for label, period in PERIODS.items():
        if label in command:
            command = command.replace(label, "")
            selected = ":" + period
            break
    if command in ("我的排名", "我的排行", "我的排行榜", "我的名次"):
        return "mine" + selected
    if command in ("排名", "排行", "排行榜", "rank", "ranking"):
        return "menu"
    for prefix in ("排行榜", "排名", "排行"):
        if command.startswith(prefix):
            kind = ALIASES.get(command[len(prefix):], "menu")
            return kind + selected if kind in ("usage", "models") else kind
    for suffix in ("排行榜", "排行", "排名"):
        if command.endswith(suffix):
            kind = ALIASES.get(command[:-len(suffix)], "menu")
            return kind + selected if kind in ("usage", "models") else kind
    return None


def public_label(label: str) -> str:
    """public_label normalizes whitespace and masks email-shaped public account labels.

    Account usernames and model names share the image label field. Email-shaped
    usernames retain only their first character and domain for public replies.
    """
    label = " ".join(label.split())
    if "@" in label:
        local, domain = label.rsplit("@", 1)
        return f"{local[:1]}***@{domain}"
    return label


def token_count(tokens: int) -> str:
    """token_count formats whole token counters for the image's bounded numeric column."""
    # Chinese count units keep large totals inside mobile-readable columns.
    if tokens >= 100_000_000:
        return f"{tokens / 100_000_000:.2f} 亿"
    if tokens >= 10_000:
        return f"{tokens / 10_000:.2f} 万"
    return f"{tokens:,}"


def usage_ranking(payload: Mapping[str, Any], period: str) -> Ranking:
    """usage_ranking preserves public API order and metric visibility in the image.

    The site's selected ordering metric becomes the primary column, and enabled
    remaining metrics become row details. Hidden counters are never formatted or
    copied into the shared document. The public endpoint already normalizes its
    ordering and visibility settings together, so unsupported combinations raise
    an error instead of producing a misleading image with an invented ordering.
    """
    metric = payload["sort_by"]
    headings = {"actual_cost": "消费金额", "requests": "调用次数", "total_tokens": "Token 用量"}
    if metric not in headings or not payload.get(f"show_{metric}"):
        raise ValueError("usage ranking metric is hidden or unsupported")
    rows = []
    for position, entry in enumerate(payload["ranking"], 1):
        counters = {}
        if payload.get("show_actual_cost"):
            counters["actual_cost"] = f"${float(entry['actual_cost']):,.4f}"
        if payload.get("show_requests"):
            counters["requests"] = f"{int(entry['requests']):,} 次"
        if payload.get("show_total_tokens"):
            counters["total_tokens"] = f"{token_count(int(entry['total_tokens']))} tokens"
        detail = " · ".join(value for key, value in counters.items() if key != metric)
        rows.append(
            RankRow(
                public_label(entry["display_name"]), counters[metric], detail,
                int(entry.get("user_id", 0)), position,
            )
        )
    return Ranking(
        "用户用量排行榜", period, headings[metric],
        "排序及指标可见性沿用网站用量榜设置", tuple(rows),
    )


def model_ranking(payload: Mapping[str, Any], period: str) -> Ranking:
    """model_ranking orders requested model names by their recorded request counts.

    Callers query the requested-model dimension for the same calendar period as
    usage rankings. Internal provider costs and provider model names stay outside
    the returned public document.
    """
    ordered = sorted(
        payload["models"],
        key=lambda entry: (-int(entry["requests"]), entry["model"]),
    )
    rows = tuple(
        RankRow(
            public_label(entry["model"]),
            f"{int(entry['requests']):,} 次",
            f"{token_count(int(entry['total_tokens']))} tokens",
            rank=position,
        )
        for position, entry in enumerate(ordered, 1)
        if int(entry["requests"]) > 0
    )
    return Ranking(
        "模型调用排行榜", period, "调用次数",
        "按用户请求的模型统计，调用次数从高到低", rows,
    )


def community_rankings(payload: Mapping[str, Any]) -> dict[str, Ranking]:
    """community_rankings formats lifetime invitations, paid prizes, and account XP.

    SQL supplies all ordered rows after deduplicating check-in dates across
    channels and retaining only completed prize payments. Experience totals and
    the level step come from the deployed account query. Integer arithmetic
    derives cumulative triangular levels from those totals, so interrupted
    streaks retain progress and each successful invitation contributes its five
    XP through the same source used for Free-group authorization.
    """
    invitations = tuple(
        RankRow(
            public_label(entry["label"]), f"{int(entry['invites']):,} 人",
            f"邀请经验 +{int(entry['invites']) * 5:,} XP",
            int(entry.get("user_id", 0)), position,
        )
        for position, entry in enumerate(payload["invites"], 1)
    )
    prizes = tuple(
        RankRow(
            public_label(entry["label"]),
            f"${float(entry['prize_amount']):,.2f}",
            f"累计中奖 {int(entry['wins']):,} 次",
            int(entry.get("user_id", 0)), position,
        )
        for position, entry in enumerate(payload["lottery"], 1)
    )
    experience = []
    for position, entry in enumerate(payload["xp"], 1):
        points, step = int(entry["exp"]), int(entry["level_step"])
        # Invert the account's cumulative triangular level thresholds exactly.
        level = (isqrt(1 + 8 * (points // step)) - 1) // 2
        experience.append(
            RankRow(
                public_label(entry["label"]), f"{points:,} XP", f"Lv.{level}",
                int(entry.get("user_id", 0)), position,
            )
        )
    return {
        "invites": Ranking(
            "用户邀请排行榜", "累计成功邀请", "邀请人数",
            "按成功邀请人数排序，每邀请 1 位好友获得 5 XP", invitations,
        ),
        "lottery": Ranking(
            "抽奖幸运儿排行榜", "累计已派奖记录", "中奖总额",
            "按已到账奖金总额排序，同额按中奖次数排序", prizes,
        ),
        "xp": Ranking(
            "等级 XP 排行榜", "累计账号经验", "累计 XP",
            "按累计 XP 排序，签到跨渠道同日去重，邀请每人 +5 XP",
            tuple(experience),
        ),
    }


def read_ranking(
    kind: str, path: Path = SNAPSHOT_PATH, now: float | None = None,
    period: str = "month",
) -> tuple[Ranking, int]:
    """read_ranking loads a recent published category or raises a replyable error.

    Exported failures remain failures even when another category refreshed
    successfully. Documents older than three minutes require a fresh export
    before the bot can show their counters as current ranking information.
    """
    snapshot = read_snapshot(path, now)
    updated = int(snapshot["updated_at"])
    entry = select_board(snapshot, kind, period)
    if entry.get("error"):
        raise RankingUnavailable(entry["error"])
    board = Ranking(
        title=entry["title"],
        period=entry["period"],
        metric=entry["metric"],
        note=entry["note"],
        rows=tuple(RankRow(**row) for row in entry["rows"][:TOP_COUNT]),
    )
    return board, updated


def read_snapshot(path: Path, now: float | None = None) -> dict[str, Any]:
    """read_snapshot reads one complete document within its three-minute freshness window.

    File and decoding errors become replyable availability messages. Callers reuse
    this document for personal summaries so every reported category shares a timestamp.
    """
    try:
        snapshot = json.loads(path.read_text(encoding="utf-8"))
        updated = int(snapshot["updated_at"])
    except (OSError, ValueError, KeyError, TypeError) as error:
        raise RankingUnavailable("排行榜正在更新，请稍后再试。") from error
    age = (time.time() if now is None else now) - updated
    if abs(age) > MAX_AGE_SECONDS:
        raise RankingUnavailable("排行榜数据正在刷新，请稍后再试。")
    return snapshot


def select_board(snapshot: Mapping[str, Any], kind: str, period: str) -> Mapping[str, Any]:
    """select_board resolves a category and explicit calendar period from one publication.

    Lifetime categories ignore the period. Monthly compatibility supports existing
    publications; other missing periods require another collection instead of relabeling data.
    """
    if kind in ("usage", "models") and "periods" in snapshot:
        return snapshot["periods"][period][kind]
    if kind in ("usage", "models") and period != "month":
        raise RankingUnavailable("排行榜周期正在更新，请稍后再试。")
    return snapshot["boards"][kind]


def personal_rankings(user_id: int, period: str = "month", path: Path = SNAPSHOT_PATH) -> str:
    """personal_rankings reports the bound account's positions across all four user boards.

    Identity comes from the bot's server-issued binding token, never a typed user
    identifier or display name. Each source stores positions before public top-ten
    truncation, including accounts outside the displayed list. Missing members
    therefore mean no qualifying activity in that category. A failed source keeps
    its own explanation, and model popularity has no individual account position.
    """
    snapshot = read_snapshot(path)
    period_name = {"day": "今日", "week": "本周", "month": "本月"}[period]
    lines = [f"我的排名 · 用量{period_name} / 其他累计"]
    for kind, title in (("usage", "用量"), ("invites", "邀请"), ("lottery", "幸运儿"), ("xp", "等级 XP")):
        board = select_board(snapshot, kind, period)
        if board.get("error"):
            lines.append(f"{title}：{board['error']}")
            continue
        if "members" not in board:
            raise RankingUnavailable("个人排名正在更新，请稍后再试。")
        row = board["members"].get(str(user_id))
        lines.append(
            f"{title}：第 {row['rank']} 名 · {row['value']}"
            if row else f"{title}：暂无符合条件的记录"
        )
    lines.append("模型榜统计全站模型调用，不设个人名次。")
    return "\n".join(lines)


def _fit_text(draw: Any, label: str, font: Any, width: int) -> str:
    """_fit_text measures and shortens labels to preserve the numeric column.

    Labels that exceed their allotted pixels receive an ellipsis. Font metrics
    account for the different widths of Chinese and Latin model names.
    """
    if draw.textlength(label, font=font) <= width:
        return label
    # Pixel truncation reserves the ellipsis before cutting mixed-width characters.
    while label and draw.textlength(label + "…", font=font) > width:
        label = label[:-1]
    return label + "…"


def render_ranking(kind: str, path: Path = SNAPSHOT_PATH, period: str = "month") -> bytes:
    """render_ranking returns a Chinese PNG for one recently exported category.

    Callers run this synchronous operation outside the event loop. Font, input,
    and PNG encoding failures propagate to the command handler for a text reply;
    each image keeps the exporter timestamp and explicit empty-state wording.
    """
    from PIL import Image, ImageDraw, ImageFont

    board, updated = read_ranking(kind, path, period=period)
    # Match the existing public status images' warm surfaces and dark foreground.
    paper, ink, muted, stripe = "#faf9f5", "#141413", "#686862", "#f3f2ed"
    width, row_height, table_top = 1080, 100, 262
    height = table_top + max(1, len(board.rows)) * row_height + 152
    image = Image.new("RGB", (width, height), paper)
    draw = ImageDraw.Draw(image)
    fonts = {
        size: ImageFont.truetype(str(FONT_PATH), size, index=2)
        for size in (21, 24, 28, 30)
    }
    bold = {
        size: ImageFont.truetype(str(BOLD_FONT_PATH), size, index=2)
        for size in (25, 31, 46)
    }
    draw.rectangle((0, 0, width, 7), fill=ink)
    draw.text((48, 35), "HELSTARE  /  排行榜", font=fonts[21], fill=muted)
    draw.text((48, 82), board.title, font=bold[46], fill=ink)
    draw.text((48, 158), board.period, font=fonts[24], fill=muted)
    draw.text((1028, 160), "TOP 10", font=bold[25], fill=ink, anchor="ra")
    draw.rounded_rectangle((32, 215, 1048, table_top), radius=10, fill=ink)
    draw.text((50, 222), "名次", font=fonts[21], fill=paper)
    draw.text(
        (143, 222), "模型" if kind == "models" else "用户",
        font=fonts[21], fill=paper,
    )
    draw.text((1020, 222), board.metric, font=fonts[21], fill=paper, anchor="ra")
    if not board.rows:
        draw.text((48, table_top + 32), "本期暂无排行数据", font=fonts[28], fill=muted)
    for position, row in enumerate(board.rows, 1):
        top = table_top + (position - 1) * row_height
        if position % 2:
            draw.rounded_rectangle(
                (32, top + 3, 1048, top + row_height - 3),
                radius=10, fill=stripe,
            )
        draw.text((52, top + 26), f"{row.rank or position:02}", font=bold[31], fill=ink)
        draw.text(
            (143, top + 12), _fit_text(draw, row.label, fonts[30], 515),
            font=fonts[30], fill=ink,
        )
        draw.text(
            (143, top + 58), _fit_text(draw, row.detail, fonts[21], 840),
            font=fonts[21], fill=muted,
        )
        value = _fit_text(draw, row.value, bold[31], 340)
        draw.text((1020, top + 14), value, font=bold[31], fill=ink, anchor="ra")
    footer = table_top + max(1, len(board.rows)) * row_height
    draw.line((48, footer + 19, 1032, footer + 19), fill="#ddded8", width=1)
    draw.text(
        (48, footer + 37), _fit_text(draw, board.note, fonts[21], 984),
        font=fonts[21], fill=muted,
    )
    stamp = datetime.fromtimestamp(updated, SHANGHAI).strftime("%Y-%m-%d %H:%M:%S")
    draw.text(
        (48, footer + 78), f"更新于 {stamp}（北京时间） · 每分钟刷新",
        font=fonts[21], fill=muted,
    )
    hint = "发送「排名」切换榜单 ·「我的排名」查询自己"
    if kind in ("usage", "models"):
        number = "1" if kind == "usage" else "2"
        hint = f"切换：排名{number} 今日 / 本周 / 本月 · 查询：我的排名"
    draw.text((48, footer + 110), hint, font=fonts[21], fill=muted)
    with io.BytesIO() as output:
        image.save(output, format="PNG")
        return output.getvalue()
