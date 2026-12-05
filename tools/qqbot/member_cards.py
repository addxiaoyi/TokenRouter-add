from __future__ import annotations

import io
from dataclasses import dataclass
from pathlib import Path

# member_cards.py renders account reports as readable Chinese PNG cards.
# Reports retain a complete text representation so an unavailable font or image
# adapter still permits the user to inspect the same account values and commands.
#
# Text wrapping measures actual font widths instead of truncating model identifiers
# or request IDs. Card height follows the wrapped content, keeping long model
# names and independently unavailable account sections visible. Drawing stays
# synchronous here so the AstrBot adapter can run it in a worker thread, while
# command formatting remains independent from Pillow and deployment font choices.


@dataclass(frozen=True)
class MemberCard:
    """MemberCard carries account report text and explicit follow-on command buttons."""

    title: str  # Account report display title.
    subtitle: str  # Scope and observation period.
    lines: tuple[str, ...]  # Complete report body lines.
    buttons: tuple[tuple[str, str], ...] = ()  # Visible label and command pairs.

    @property
    def text(self) -> str:
        """text returns the complete readable report including its follow-on commands."""
        hints = tuple(command for _, command in self.buttons)
        tail = ("", "可发送：" + " / ".join(hints)) if hints else ()
        return "\n".join((self.title, self.subtitle, "", *self.lines, *tail))


def render_card(card: MemberCard, font_path: Path | None = None) -> bytes:
    """render_card draws a measured-width PNG using installed Chinese fonts.

    Font discovery supports production Linux and local Windows. Missing fonts
    raise an error for the adapter's complete text fallback; callers run rendering
    outside the event loop so message handling remains responsive during drawing.
    Measured lines determine height before publication, retaining complete model
    identifiers across wrapped lines instead of clipping them at the card edge.
    Rendered commands remain visible even when the platform omits the optional
    button keyboard.
    """
    from PIL import Image, ImageDraw, ImageFont

    candidates = (
        Path("/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc"),
        Path("C:/Windows/Fonts/msyh.ttc"),
    )
    path = font_path or next((path for path in candidates if path.exists()), None)
    if path is None:
        raise OSError("Chinese card font is unavailable")
    # Noto stores Simplified Chinese at index two; Windows YaHei uses its
    # default face for the same account report text.
    face = 2 if path.name.startswith("NotoSansCJK") else 0
    fonts = {size: ImageFont.truetype(str(path), size, index=face) for size in (23, 28, 44)}
    width = 960
    margin = 48
    ink = "#222320"
    muted = "#686A62"
    measuring = ImageDraw.Draw(Image.new("RGB", (width, 1)))
    wrapped = []
    for text, size, color in (
        ("HELSTARE / 个人账户", 23, muted),
        (card.title, 44, ink),
        (card.subtitle, 23, muted),
        ("", 23, muted),
        *((line, 28, ink) for line in card.lines),
        ("", 23, muted),
        *((f"{label}：{command}", 23, muted) for label, command in card.buttons),
    ):
        line = ""
        for char in text:
            if line and measuring.textlength(line + char, font=fonts[size]) > width - margin * 2:
                wrapped.append((line, size, color))
                line = ""
            line += char
        wrapped.append((line, size, color))
    height = margin * 2 + sum(size + 20 for _, size, _ in wrapped)
    image = Image.new("RGB", (width, height), "#F7F6F1")
    draw = ImageDraw.Draw(image)
    top = margin
    for line, size, color in wrapped:
        draw.text((margin, top), line, font=fonts[size], fill=color)
        top += size + 20
    with io.BytesIO() as stream:
        image.save(stream, format="PNG")
        return stream.getvalue()
