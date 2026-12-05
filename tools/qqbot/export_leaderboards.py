from __future__ import annotations

import json
import logging
import subprocess
from dataclasses import asdict
from datetime import datetime, timedelta
from pathlib import Path
from typing import Any
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode
from urllib.request import Request, urlopen

from leaderboards import TOP_COUNT, SHANGHAI, Ranking, community_rankings, model_ranking, usage_ranking

# export_leaderboards.py publishes public bot rankings from the site's APIs and
# a read-only database query. Usage keeps the website's visibility policy, model
# statistics use requested model names, and community totals reuse the deployed
# experience query with its cross-channel deduplication and invitation weight.
#
# The server runs this exporter once per minute outside AstrBot, keeping database
# access and administrator credentials away from message parsing and rendering.
# Each source records its own failure in the published document. Replacement
# happens only after JSON serialization completes, allowing simultaneous bot
# readers to see one complete collection while retaining its collection time.

# Host paths share public aggregates with AstrBot while retaining existing secret
# files and the deployed account experience query at their current locations.
ROOT = Path(__file__).resolve().parent
SHARED = ROOT / "shared"
API_BASE = "http://127.0.0.1:3202/api/v1"
SNAPSHOT = SHARED / "leaderboards.json"
WEBSITE_SNAPSHOT = Path("/opt/tokenrouter/data/leaderboards.json")
LOGGER = logging.getLogger("qqbot.rankings")


def read_api(path: str, params: dict[str, str]) -> dict[str, Any]:
    """read_api reads one authenticated aggregate response using the existing token.

    HTTP and decoding failures propagate without response bodies or credentials.
    Callers publish an error for that category while continuing other sources.
    """
    token = (SHARED / "admin-token.txt").read_text(encoding="utf-8").strip()
    request = Request(
        f"{API_BASE}{path}?{urlencode(params)}",
        headers={"Authorization": f"Bearer {token}", "Accept": "application/json"},
    )
    with urlopen(request, timeout=12) as response:
        envelope = json.load(response)
    payload = envelope["data"]
    if not isinstance(payload, dict):
        raise ValueError("ranking API returned an invalid aggregate")
    return payload


def read_community() -> dict[str, Any]:
    """read_community executes community ranking SQL inside a read-only transaction.

    The adjacent deployed experience query supplies account totals and level
    steps. SQL errors stop this collection, and only aggregate rows return to
    the exporter for public-label formatting.
    """
    experience = (
        (ROOT / "experience_totals.sql")
        .read_text(encoding="utf-8").strip().removesuffix(";")
    )
    query = (ROOT / "community_rankings.sql").read_text(encoding="utf-8")
    query = query.replace("/* EXPERIENCE_TOTALS */", experience)
    return read_sql(query)


def read_sql(query: str, selectors: dict[str, str] | None = None) -> Any:
    """read_sql executes a parameterized aggregate in a read-only database transaction.

    Only trusted repository queries enter this function. Named psql variables
    carry calendar bounds; query errors propagate without printing account records.
    """
    variables = [part for key, value in (selectors or {}).items() for part in ("-v", f"{key}={value}")]
    execution = subprocess.run(
        [
            "docker", "exec", "-i", "tokenrouter-postgres", "psql",
            "-U", "tokenrouter", "-d", "tokenrouter", "-X", "-qAt",
            "-v", "ON_ERROR_STOP=1",
            *variables,
        ],
        input=(
            "BEGIN READ ONLY; SET LOCAL statement_timeout='15s';\n"
            + query + "\nCOMMIT;"
        ),
        capture_output=True,
        text=True,
        timeout=20,
    )
    if execution.returncode:
        raise RuntimeError(f"community ranking SQL failed (exit {execution.returncode})")
    return json.loads(execution.stdout)


def read_usage(policy: dict[str, Any], start: datetime, end: datetime) -> dict[str, Any]:
    """read_usage ranks every eligible payer before any public top-ten truncation.

    The public API supplies ordering and visibility policy. SQL follows the
    raw usage repository's payer grouping, positive eligibility, and tie breakers,
    retaining full positions for authenticated self queries. Only enabled counters
    survive formatting into the publication, keeping hidden amounts outside both
    public rows and the private account-position index.
    """
    metric = policy["sort_by"]
    ordering = {
        "actual_cost": "actual_cost DESC, total_tokens DESC, requests DESC, user_id ASC",
        "requests": "requests DESC, total_tokens DESC, actual_cost DESC, user_id ASC",
        "total_tokens": "total_tokens DESC, requests DESC, actual_cost DESC, user_id ASC",
    }[metric]
    query = (ROOT / "usage_rankings.sql").read_text(encoding="utf-8")
    query = query.replace("/* ELIGIBILITY */", f"{metric} > 0")
    query = query.replace("/* ORDERING */", ordering)
    entries = read_sql(query, {"start": start.isoformat(), "end": end.isoformat()})
    return {**policy, "ranking": entries}


def calendar_windows(now: datetime) -> dict[str, tuple[datetime, datetime, str]]:
    """calendar_windows returns Shanghai day, Monday-based week, and month reporting windows.

    Every end is tomorrow's exclusive midnight, matching date-only API queries.
    The caller supplies an aware timestamp so UTC dates cannot shift local boundaries.
    """
    local = now.astimezone(SHANGHAI)
    today = local.replace(hour=0, minute=0, second=0, microsecond=0)
    end = today + timedelta(days=1)
    starts = {"day": today, "week": today - timedelta(days=today.weekday()), "month": today.replace(day=1)}
    labels = {"day": "今日", "week": "本周", "month": "本月"}
    return {
        key: (start, end, f"{labels[key]} · {start:%Y-%m-%d} 至 {today:%Y-%m-%d}（北京时间）")
        for key, start in starts.items()
    }


def publish_board(board: Ranking, policy: dict[str, Any] | None = None) -> dict[str, Any]:
    """publish_board separates public leaders from complete internal account positions.

    The website handler projects only ten rows and the authenticated account's
    index entry. Model rows have no account identifiers and therefore no personal
    index. User positions are assigned before truncation, preserving exact ranks
    for accounts outside the public list and distinguishing inactivity from
    collection failure. Account IDs remain internal lookup keys throughout publication.
    """
    encoded = asdict(board)
    encoded["total"] = len(board.rows)
    encoded["members"] = {
        str(row.user_id): asdict(row) for row in board.rows if row.user_id
    }
    encoded["rows"] = encoded["rows"][:TOP_COUNT]
    if policy is not None:
        encoded["policy"] = {
            key: policy[key] for key in ("sort_by", "show_actual_cost", "show_requests", "show_total_tokens")
        }
    return encoded


def collect_rankings(now: datetime) -> dict[str, Any]:
    """collect_rankings gathers five categories with independent source error replies.

    Usage and models cover the Shanghai day, Monday-based week, and month.
    Community categories cover retained completed activity. A failed category
    receives explicit error wording instead of borrowing an older successful
    value, while successful categories keep the shared collection timestamp.
    """
    local = now.astimezone(SHANGHAI)
    boards = {}
    periods = {}
    for key, (start, end, period) in calendar_windows(local).items():
        params = {"start_date": f"{start:%Y-%m-%d}", "end_date": f"{local:%Y-%m-%d}", "timezone": "Asia/Shanghai"}
        current = {}
        for kind in ("usage", "models"):
            try:
                if kind == "usage":
                    policy = read_api("/usage/ranking", params)
                    board = usage_ranking(read_usage(policy, start, end), period)
                    current[kind] = publish_board(board, policy)
                else:
                    payload = read_api("/admin/dashboard/models", {**params, "model_source": "requested"})
                    current[kind] = publish_board(model_ranking(payload, period))
            except (
                HTTPError, URLError, OSError, ValueError, KeyError, TypeError,
                RuntimeError, subprocess.SubprocessError,
            ) as error:
                # A failed period retains its own failure, preventing another period's
                # successful response from supplying incorrectly labeled counters to readers.
                disabled = kind == "usage" and isinstance(error, HTTPError) and error.code == 403
                message = "网站用量排行榜当前已关闭。" if disabled else "该排行榜暂时无法读取，请稍后再试。"
                current[kind] = {"error": message}
                reason = f"HTTP {error.code}" if isinstance(error, HTTPError) else type(error).__name__
                LOGGER.error("%s/%s collection failed (%s)", kind, key, reason)
        periods[key] = current
    boards.update(periods["month"])
    try:
        community = community_rankings(read_community())
        boards.update({kind: publish_board(board) for kind, board in community.items()})
    except (
        OSError, ValueError, KeyError, TypeError, RuntimeError,
        subprocess.SubprocessError,
    ) as error:
        # Preserve successful API categories while marking all three categories
        # sharing the failed database collection as unavailable to bot users.
        for kind in ("invites", "lottery", "xp"):
            boards[kind] = {"error": "该排行榜暂时无法读取，请稍后再试。"}
        LOGGER.error("community collection failed (%s)", type(error).__name__)
    return {"updated_at": int(local.timestamp()), "boards": boards, "periods": periods}


def main() -> None:
    """main publishes one completed aggregate document for concurrent bot readers.

    Run on the relay server with the existing shared token and experience SQL.
    Serialization and the staging write finish before the shared path is
    replaced. Bot requests opening that path therefore read either complete
    document during publication. File errors propagate so the scheduler reports
    failure, and an older document retains its original timestamp until its
    freshness window expires.
    """
    snapshot = collect_rankings(datetime.now(SHANGHAI))
    encoded = json.dumps(snapshot, ensure_ascii=False)
    staging = SNAPSHOT.with_suffix(".tmp")
    # Publish after serialization and writing finish so concurrent image requests
    # never read a partially written document with incomplete category rows.
    staging.write_text(encoded, encoding="utf-8")
    staging.replace(SNAPSHOT)
    # The application already mounts its data directory. Publish the same encoded
    # document there so web readers need neither bot secrets nor an additional mount.
    website_staging = WEBSITE_SNAPSHOT.with_suffix(".tmp")
    website_staging.write_text(encoded, encoding="utf-8")
    website_staging.replace(WEBSITE_SNAPSHOT)
    collections = {**snapshot["boards"], **{
        f"{kind}/{period}": board
        for period, boards in snapshot["periods"].items() for kind, board in boards.items()
    }}
    counts = {kind: len(board.get("rows", [])) for kind, board in collections.items()}
    failures = [kind for kind, board in collections.items() if board.get("error")]
    print(json.dumps({"rows": counts, "unavailable": failures}))


if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO, format="%(levelname)s %(name)s %(message)s")
    main()
