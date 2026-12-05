import json
import sys
import tempfile
import unittest
from dataclasses import asdict
from datetime import datetime, timezone
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parent))

from leaderboards import (
    KINDS,
    Ranking,
    RankingUnavailable,
    community_rankings,
    model_ranking,
    personal_rankings,
    public_label,
    rank_command,
    read_ranking,
    usage_ranking,
)

# test_leaderboards.py exercises ranking commands, public counters, and freshness
# rules without contacting QQ or production services. Fixtures distinguish
# hidden metrics from zero counters and preserve the account's cumulative XP
# thresholds when invitations and historical check-ins contribute together.


class LeaderboardTests(unittest.TestCase):
    """LeaderboardTests protects the public command, formatting, and freshness contracts."""

    def test_category_commands_and_unrelated_chat(self):
        """Ranking selections carry category identity in the incoming command.

        The five numbered choices and text aliases resolve while ordinary
        conversation, including bare numbers, remains available to other handlers.
        """
        for position, kind in enumerate(KINDS, 1):
            self.assertEqual(rank_command(f"排名{position}"), kind)
        self.assertEqual(rank_command(" /排名 等级 XP "), "xp")
        self.assertEqual(rank_command("抽奖幸运儿排行榜"), "lottery")
        self.assertEqual(rank_command("模型调用排行"), "models")
        self.assertEqual(rank_command("排名"), "menu")
        self.assertEqual(rank_command("排名9"), "menu")
        self.assertIsNone(rank_command("1"))
        self.assertIsNone(rank_command("签到"))
        self.assertEqual(rank_command("排名1 本周"), "usage:week")
        self.assertEqual(rank_command("今日模型调用排名"), "models:day")
        self.assertEqual(rank_command("我的排名 本月"), "mine:month")
        self.assertEqual(rank_command("我的名次"), "mine")

    def test_calendar_windows_use_shanghai_and_monday(self):
        """UTC dates can differ from the Shanghai calendar used by the selector.

        A Monday just after local midnight starts both today's and this week's
        reports while the month retains its own first-day boundary.
        """
        from export_leaderboards import calendar_windows

        windows = calendar_windows(datetime(2026, 11, 29, 16, 30, tzinfo=timezone.utc))
        self.assertEqual(windows["day"][0].isoformat(), "2026-11-30T00:00:00+08:00")
        self.assertEqual(windows["week"][0], windows["day"][0])
        self.assertEqual(windows["month"][0].day, 1)
        self.assertEqual(windows["day"][1].isoformat(), "2026-12-01T00:00:00+08:00")

    def test_personal_rank_survives_public_limit_and_duplicate_names(self):
        """A bound account outside the displayed leaders needs its complete position.

        Duplicate public labels deliberately share different user identifiers so
        the personal lookup must follow account identity rather than the nickname.
        """
        from export_leaderboards import publish_board
        import time

        entries = [
            {"user_id": uid, "label": "same name", "exp": 200 - uid, "level_step": 7}
            for uid in range(1, 122)
        ]
        board = publish_board(community_rankings({"invites": [], "lottery": [], "xp": entries})["xp"])
        self.assertEqual(len(board["rows"]), 10)
        self.assertEqual(board["members"]["121"]["rank"], 121)
        self.assertEqual(board["total"], 121)
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "ranks.json"
            path.write_text(json.dumps({
                "updated_at": int(time.time()),
                "boards": {"xp": board, "usage": {"error": "关闭"}, "invites": {"members": {}}, "lottery": {"members": {}}},
            }), encoding="utf-8")
            summary = personal_rankings(121, path=path)
            self.assertIn("等级 XP：第 121 名", summary)
            self.assertIn("邀请：暂无符合条件的记录", summary)
            self.assertIn("用量：关闭", summary)

    def test_usage_visibility_and_source_order(self):
        """The public ranking endpoint controls metric visibility and row order.

        Hidden money and request fields remain absent even when raw rows contain
        those values, and the selected token counter remains the primary value.
        """
        board = usage_ranking({
            "sort_by": "total_tokens", "show_total_tokens": True,
            "show_actual_cost": False, "show_requests": False,
            "ranking": [
                {"display_name": "first", "total_tokens": 20, "actual_cost": 999, "requests": 12},
                {"display_name": "second", "total_tokens": 10, "actual_cost": 1000, "requests": 30},
            ],
        }, "本月")
        self.assertEqual([row.label for row in board.rows], ["first", "second"])
        self.assertEqual(board.rows[0].value, "20 tokens")
        self.assertEqual(board.rows[0].detail, "")
        self.assertNotIn("999", json.dumps(asdict(board)))

    def test_usage_rejects_hidden_sort_metric(self):
        """The primary value must agree with the site's visibility policy.

        A malformed response with a hidden ordering metric raises an error so
        the exporter can mark that category unavailable instead of exposing it.
        """
        with self.assertRaises(ValueError):
            usage_ranking({"sort_by": "actual_cost", "show_actual_cost": False}, "本月")

    def test_models_sort_by_calls_and_omit_internal_costs(self):
        """Model popularity measures recorded calls rather than monetary totals.

        The ordering follows requests with stable name ties, and private provider
        cost fields stay outside the public ranking document.
        """
        board = model_ranking({"models": [
            {"model": "large", "requests": 2, "total_tokens": 50000, "provider_cost": 777},
            {"model": "small", "requests": 9, "total_tokens": 2, "provider_cost": 888},
        ]}, "本月")
        self.assertEqual([row.label for row in board.rows], ["small", "large"])
        self.assertEqual(board.rows[0].value, "9 次")
        self.assertNotIn("provider_cost", json.dumps(asdict(board)))

    def test_cumulative_xp_levels_and_invitation_weight(self):
        """Experience ranks use cumulative triangular thresholds shared with account access.

        Threshold neighbors retain partial progress, and the invitation image
        explains the configured five XP for each successful invited friend.
        """
        points = (0, 6, 7, 20, 21, 41, 42, 69, 70, 105)
        boards = community_rankings({
            "invites": [{"label": "inviter", "invites": 3}], "lottery": [],
            "xp": [{"label": str(exp), "exp": exp, "level_step": 7} for exp in points],
        })
        self.assertEqual([row.detail for row in boards["xp"].rows], [
            "Lv.0", "Lv.0", "Lv.1", "Lv.1", "Lv.2", "Lv.2", "Lv.3", "Lv.3", "Lv.4", "Lv.5",
        ])
        self.assertEqual(boards["invites"].rows[0].detail, "邀请经验 +15 XP")

    def test_email_and_control_characters(self):
        """Public image labels retain names while masking email-shaped usernames.

        Embedded newlines collapse to spaces so one identity stays inside its
        intended row without introducing an additional image line.
        """
        self.assertEqual(public_label("alice@example.invalid"), "a***@example.invalid")
        self.assertEqual(public_label("模型\n名称"), "模型 名称")

    def test_snapshot_freshness_and_source_failure(self):
        """A published timestamp belongs to its own completed collection.

        Fresh documents can still report a category failure, and expired
        documents require another export before their counters can be rendered.
        """
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "rankings.json"
            board = Ranking("空榜", "本月", "调用", "说明", ())
            path.write_text(json.dumps({"updated_at": 1000, "boards": {
                "models": asdict(board), "usage": {"error": "排行榜关闭"},
            }}), encoding="utf-8")
            self.assertEqual(read_ranking("models", path, now=1100)[0], board)
            with self.assertRaisesRegex(RankingUnavailable, "关闭"):
                read_ranking("usage", path, now=1100)
            with self.assertRaisesRegex(RankingUnavailable, "刷新"):
                read_ranking("models", path, now=1181)

    def test_one_failed_api_preserves_other_categories(self):
        """Independent source collection preserves categories with successful current reads.

        A disabled usage endpoint produces its explicit failure while model,
        invitation, prize, and experience categories retain their current rows.
        """
        import export_leaderboards as exporter
        from urllib.error import HTTPError

        def api_response(path, params):
            """api_response supplies one disabled source beside a valid model aggregate."""
            if path == "/usage/ranking":
                raise HTTPError("https://example.invalid", 403, "disabled", {}, None)
            return {"models": []}

        with patch.object(exporter, "read_api", side_effect=api_response), patch.object(
            exporter, "read_community", return_value={"invites": [], "lottery": [], "xp": []},
        ), self.assertLogs(exporter.LOGGER, level="ERROR"):
            snapshot = exporter.collect_rankings(exporter.datetime.now(exporter.SHANGHAI))
        self.assertIn("关闭", snapshot["boards"]["usage"]["error"])
        for kind in KINDS[1:]:
            self.assertNotIn("error", snapshot["boards"][kind])


if __name__ == "__main__":
    unittest.main()
