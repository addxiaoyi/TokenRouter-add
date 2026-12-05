from __future__ import annotations

import asyncio
import logging
from typing import Any, Callable

from .member_api import ApiError
from .member_cards import render_card
from .member_commands import MemberCommand
from .member_service import MemberFeatures

# member_astrbot.py adapts account cards to AstrBot replies and existing
# QQ keyboard helpers. Account reads and notification preferences belong to the
# service modules; this adapter owns only picture rendering, conversation replies,
# and the complete text representation used when drawing becomes unavailable.
#
# Binding checks surround asynchronous reads and rendering because an account
# can change while those operations are running. Keyboards contain report titles
# and explicit commands while account values remain inside the account card.
# Drawing runs in a worker thread, keeping the bot event loop available for
# cancellation and other incoming messages. Replies follow the incoming group
# or private conversation, while account reads always use the command sender.

# These limits keep the inline keyboard within five rows while cards retain every command.
MAX_BUTTONS = 10
LOG = logging.getLogger(__name__)


class MemberReplies:
    """MemberReplies renders account service cards in the incoming AstrBot conversation."""

    def __init__(self, features: MemberFeatures, send_keyboard: Callable,
                 build_keyboard: Callable, incoming_id: Callable):
        """__init__ retains the account service and existing passive keyboard operations.

        The plugin supplies its adapter-compatible helpers instead of this module
        selecting message identifiers or opening a separate private QQ reply transport.
        """
        self.features = features  # Bound account service owner.
        self.send_keyboard = send_keyboard  # Existing passive keyboard sender.
        self.build_keyboard = build_keyboard  # Existing QQ button layout builder.
        self.incoming_id = incoming_id  # Incoming message identity extractor.

    async def reply(self, event: Any, command: MemberCommand, sender: str) -> Any:
        """reply renders one account report and its explicit follow-on keyboard.

        Reports use the sender's existing binding in both groups and private chats.
        The incoming event determines the keyboard destination, keeping group identity
        separate from account ownership. Changed bindings postpone publication until retry.

        Complete card text remains available when drawing fails, while printed
        commands preserve actions when the QQ keyboard is unavailable. Keyboard
        content contains report titles and commands; balances, subscriptions, and
        request diagnostics appear in the same conversation as the explicit query.
        """
        try:
            token = self.features.token_for(sender)
            card = await self.features.card(command, sender)
            try:
                png = await asyncio.to_thread(render_card, card)
            except Exception as error:
                # Rendering failures retain the complete account report; the
                # binding check still precedes publishing that text in the conversation.
                LOG.warning("member card render failed (%s)", type(error).__name__)
                if self.features.token_for(sender) != token:
                    return event.plain_result("账户绑定刚刚更新，请重新发送指令。")
                return event.plain_result(card.text)
            if self.features.token_for(sender) != token:
                return event.plain_result("账户绑定刚刚更新，请重新发送指令。")
            msg_id = self.incoming_id(event)
            if card.buttons and msg_id:
                # The passive keyboard limits visible buttons, while rendered
                # command hints retain every choice for accounts with more groups.
                buttons = card.buttons[:MAX_BUTTONS]
                rows = tuple(buttons[index:index + 2] for index in range(0, len(buttons), 2))
                is_group = not event.is_private_chat()
                target = str(event.get_group_id()) if is_group else sender
                await self.send_keyboard(is_group, target, {
                    "msg_type": 2, "markdown": {"content": card.title + " · 常用操作"},
                    "keyboard": self.build_keyboard(rows, "member"), "msg_id": msg_id, "msg_seq": 3,
                })
            if self.features.token_for(sender) != token:
                return event.plain_result("账户绑定刚刚更新，请重新发送指令。")
            import astrbot.api.message_components as components

            return event.chain_result([components.Image.fromBytes(png)])
        except (ApiError, ValueError) as error:
            return event.plain_result(str(error))
        except Exception as error:
            LOG.error("member query failed (%s)", type(error).__name__)
            return event.plain_result("个人查询暂不可用，请稍后再试。")
