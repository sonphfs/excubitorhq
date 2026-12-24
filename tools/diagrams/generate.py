# SPDX-License-Identifier: Apache-2.0
"""Generate the architecture diagrams as draw.io sources and SVG images.

Each diagram is described once in specs.py and written as <name>.drawio and
<name>.svg. When the local, untracked file labels.vi.json exists, translated
copies <name>.vi.drawio and <name>.vi.svg are written too. The .drawio files open in draw.io for manual
editing; the SVG files are drawn from the same geometry by this script, so
no draw.io installation is needed to rebuild them.

Usage: python3 tools/diagrams/generate.py [output_dir]
"""
import json
import os
import re
import sys
from xml.sax.saxutils import escape, quoteattr

from specs import DIAGRAMS

STYLES = {
    # kind: (fill, stroke, drawio extra style, dashed)
    "role": ("#dae8fc", "#6c8ebf", "rounded=1;arcSize=8;", False),
    "db": ("#fff2cc", "#d6b656", "shape=cylinder3;boundedLbl=1;size=12;", False),
    "ext": ("#f5f5f5", "#666666", "rounded=1;arcSize=8;", False),
    "actor": ("#d5e8d4", "#82b366", "rounded=1;arcSize=30;", False),
    "core": ("#1f4e79", "#163a5a", "rounded=1;arcSize=8;fontColor=#ffffff;fontStyle=1;", False),
    "card_blue": ("#ffffff", "#2f6fb5", "rounded=1;arcSize=6;shadow=1;strokeWidth=2;", False),
    "card_green": ("#ffffff", "#2e8b57", "rounded=1;arcSize=6;shadow=1;strokeWidth=2;", False),
    "card_amber": ("#ffffff", "#c77d1a", "rounded=1;arcSize=6;shadow=1;strokeWidth=2;", False),
    "card_purple": ("#ffffff", "#7b4fb3", "rounded=1;arcSize=6;shadow=1;strokeWidth=2;", False),
    "card_red": ("#ffffff", "#b85450", "rounded=1;arcSize=6;shadow=1;strokeWidth=2;", False),
    "card_grey": ("#fafafa", "#8a8f98", "rounded=1;arcSize=6;strokeWidth=1;", False),
    "band": ("#1f4e79", "#163a5a", "rounded=1;arcSize=20;fontColor=#ffffff;fontStyle=1;fontSize=15;", False),
    "chip": ("#eef2f7", "#aab4c3", "rounded=1;arcSize=50;fontSize=12;", False),
    "note": ("#fffbe6", "#b8a04a", "shape=note;size=12;", False),
    "group": ("#f8f9fa", "#868e96", "verticalAlign=top;align=left;spacingLeft=10;spacingTop=4;fontStyle=1;", True),
    "trusted": ("#edf7ed", "#4f8a4f", "verticalAlign=top;align=left;spacingLeft=10;spacingTop=4;fontStyle=1;", True),
    "untrusted": ("#fdeeee", "#b85450", "verticalAlign=top;align=left;spacingLeft=10;spacingTop=4;fontStyle=1;", True),
    "third": ("#fff4e5", "#c77d1a", "verticalAlign=top;align=left;spacingLeft=10;spacingTop=4;fontStyle=1;", True),
    "table": ("#ffffff", "#1f4e79", "align=left;verticalAlign=top;spacingLeft=6;spacingTop=2;fontFamily=Courier New;fontSize=11;", False),
    "tname": ("#ffffff", "#1f4e79", "rounded=1;arcSize=20;fontFamily=Courier New;fontSize=12;", False),
    "stub": ("#f1f3f5", "#868e96", "rounded=1;arcSize=20;fontFamily=Courier New;fontSize=12;", True),
}
GROUPS = {"group", "trusted", "untrusted", "third"}
# Labels of these kinds are identifiers from the schema and are never translated.
VERBATIM = {"table", "stub", "tname"}
MONO = "Menlo, Consolas, monospace"
FONT = "Helvetica, Arial, sans-serif"
LINE = 17


TRANSLATIONS = {}


def text_of(label, lang=0):
    """English label, or its translation when lang is 1."""
    return TRANSLATIONS.get(label, label) if lang else label


def side_fraction(node, point):
    """Return (fx, fy) in 0..1 of a point on the node border, for draw.io exit/entry."""
    _, _, x, y, w, h, _ = node
    return (min(max((point[0] - x) / w, 0), 1), min(max((point[1] - y) / h, 0), 1))


def to_drawio(diagram, lang):
    nodes = {n[0]: n for n in diagram["nodes"]}
    out = ['<mxfile host="app.diagrams.net" agent="tools/diagrams/generate.py">',
           "<diagram name=%s id=%s>" % (quoteattr(text_of(diagram["title"], lang)), quoteattr(diagram["name"])),
           '<mxGraphModel dx="%d" dy="%d" grid="1" gridSize="10" guides="1" page="0" math="0" shadow="0">'
           % (diagram["size"][0], diagram["size"][1]),
           '<root><mxCell id="0"/><mxCell id="1" parent="0"/>']
    for nid, kind, x, y, w, h, label in diagram["nodes"]:
        fill, stroke, extra, dashed = STYLES[kind]
        style = "whiteSpace=wrap;html=1;fontSize=13;fillColor=%s;strokeColor=%s;%s%s" % (
            fill, stroke, extra, "dashed=1;" if dashed else "")
        if kind == "table":
            head, rows = label.split("\n")[0], [r.split("|") for r in label.split("\n")[1:]]
            value = "<b>%s</b><hr>" % escape(head) + "<br>".join(
                escape("%-2s %s  %s" % (tag, col, typ)).replace(" ", "&nbsp;") for tag, col, typ in rows)
        else:
            value = escape(text_of(label, lang)).replace("\n", "<br>")
        out.append('<mxCell id=%s value=%s style=%s vertex="1" parent="1"><mxGeometry x="%d" y="%d" width="%d" height="%d" as="geometry"/></mxCell>'
                   % (quoteattr(nid), quoteattr(value), quoteattr(style), x, y, w, h))
    for i, edge in enumerate(diagram["edges"]):
        src, dst, pts, label = edge[0], edge[1], edge[2], edge[3]
        opts = edge[4] if len(edge) > 4 else {}
        ex, ey = side_fraction(nodes[src], pts[0])
        nx, ny = side_fraction(nodes[dst], pts[-1])
        style = ("edgeStyle=orthogonalEdgeStyle;rounded=0;html=1;fontSize=12;labelBackgroundColor=#ffffff;"
                 "exitX=%.3f;exitY=%.3f;exitDx=0;exitDy=0;entryX=%.3f;entryY=%.3f;entryDx=0;entryDy=0;endArrow=block;endFill=1;"
                 % (ex, ey, nx, ny))
        if opts.get("both"):
            style += "startArrow=block;startFill=1;"
        if opts.get("dashed"):
            style += "dashed=1;"
        way = "".join('<mxPoint x="%d" y="%d"/>' % p for p in pts[1:-1])
        geo = '<mxGeometry relative="1" as="geometry">%s</mxGeometry>' % (
            '<Array as="points">%s</Array>' % way if way else "")
        out.append('<mxCell id="e%d" value=%s style=%s edge="1" parent="1" source=%s target=%s>%s</mxCell>'
                   % (i, quoteattr(escape(text_of(label, lang))), quoteattr(style), quoteattr(src), quoteattr(dst), geo))
    out.append("</root></mxGraphModel></diagram></mxfile>")
    return "\n".join(out) + "\n"


def svg_text(x, y, lines, anchor="middle", weight="normal", size=13, fill="#1a1a1a"):
    parts = ['<text x="%.1f" y="%.1f" text-anchor="%s" font-family="%s" font-size="%d" font-weight="%s" fill="%s">'
             % (x, y, anchor, FONT, size, weight, fill)]
    for i, line in enumerate(lines):
        parts.append('<tspan x="%.1f" dy="%d">%s</tspan>' % (x, 0 if i == 0 else LINE, escape(line)))
    parts.append("</text>")
    return "".join(parts)


def svg_node(node, lang):
    _, kind, x, y, w, h, label = node
    fill, stroke, _, dashed = STYLES[kind]
    lines = text_of(label, lang).split("\n")
    dash = ' stroke-dasharray="7 5"' if dashed else ""
    out = []
    if kind == "table":
        out.append('<rect x="%d" y="%d" width="%d" height="%d" rx="4" fill="%s" stroke="%s" stroke-width="1.2" filter="url(#shadow)"/>'
                   % (x, y, w, h, fill, stroke))
        out.append('<path d="M%d,%d h%d a4,4 0 0 1 4,4 v22 h-%d v-22 a4,4 0 0 1 4,-4 z" fill="%s"/>' % (x + 4, y, w - 8, w, stroke))
        out.append('<text x="%d" y="%d" font-family="%s" font-size="13" font-weight="bold" fill="#ffffff">%s</text>'
                   % (x + 10, y + 18, MONO, escape(lines[0])))
        for i, row in enumerate(lines[1:]):
            tag, col, typ = row.split("|")
            ry = y + 26 + 16 * i + 14
            if tag:
                out.append('<text x="%d" y="%d" font-family="%s" font-size="9.5" font-weight="bold" fill="%s">%s</text>'
                           % (x + 8, ry - 1, MONO, "#b8860b" if tag == "PK" else "#2f6fb5", tag))
            out.append('<text x="%d" y="%d" font-family="%s" font-size="11.5" font-weight="%s" fill="#1a1a1a">%s</text>'
                       % (x + 28, ry, MONO, "bold" if tag == "PK" else "normal", escape(col)))
            out.append('<text x="%d" y="%d" text-anchor="end" font-family="%s" font-size="10.5" fill="#6b7785">%s</text>'
                       % (x + w - 8, ry, MONO, escape(typ)))
        return "".join(out)
    if kind in ("stub", "tname"):
        out.append('<rect x="%d" y="%d" width="%d" height="%d" rx="6" fill="%s" stroke="%s" stroke-width="1.2"%s/>'
                   % (x, y, w, h, fill, stroke, dash))
        out.append('<text x="%.1f" y="%.1f" text-anchor="middle" font-family="%s" font-size="%s" fill="#3d4756">%s</text>'
                   % (x + w / 2, y + h / 2 + 4, MONO, "10.5" if kind == "tname" else "11.5", escape(lines[0])))
        return "".join(out)
    if kind == "db":
        r = 12
        out.append('<path d="M%d,%d a%d,%d 0 0 1 %d,0 v%d a%d,%d 0 0 1 -%d,0 z" fill="%s" stroke="%s" stroke-width="1.5"/>'
                   % (x, y + r, w / 2, r, w, h - 2 * r, w / 2, r, w, fill, stroke))
        out.append('<path d="M%d,%d a%d,%d 0 0 0 %d,0" fill="none" stroke="%s" stroke-width="1.5"/>'
                   % (x, y + r, w / 2, r, w, stroke))
        cy = y + r + (h - r) / 2
    elif kind.startswith("card_") and kind != "card_grey":
        out.append('<rect x="%d" y="%d" width="%d" height="%d" rx="8" fill="%s" stroke="%s" stroke-width="1.2" filter="url(#shadow)"/>'
                   % (x, y, w, h, fill, stroke))
        out.append('<path d="M%d,%d h6 v%d h-6 a8,8 0 0 1 -8,-8 v-%d a8,8 0 0 1 8,-8 z" fill="%s"/>'
                   % (x + 8, y, h, h - 16, stroke))
        cy = y + h / 2
    else:
        radius = {"actor": 18, "role": 8, "ext": 8, "core": 8, "note": 2, "band": 10, "chip": h // 2}.get(kind, 6)
        shadow = "" if kind in GROUPS or kind in ("chip", "note", "card_grey") else ' filter="url(#shadow)"'
        out.append('<rect x="%d" y="%d" width="%d" height="%d" rx="%d" fill="%s" stroke="%s" stroke-width="1.5"%s%s/>'
                   % (x, y, w, h, radius, fill, stroke, dash, shadow))
        cy = y + h / 2
    if kind in GROUPS:
        out.append(svg_text(x + 12, y + 21, lines, anchor="start", weight="bold", size=14, fill=stroke))
    else:
        color = "#ffffff" if kind in ("core", "band") else "#1a1a1a"
        first = cy - (len(lines) - 1) * LINE / 2 + 4.5
        if kind == "chip":
            out.append(svg_text(x + w / 2, first, lines, size=12, fill="#3d4756"))
        elif kind.startswith("card_"):
            title = stroke if kind != "card_grey" else "#3d4756"
            out.append(svg_text(x + w / 2 + 3, first, lines[:1], weight="bold", size=14, fill=title))
            if len(lines) > 1:
                out.append(svg_text(x + w / 2 + 3, first + LINE + 2, lines[1:], fill=color))
        else:
            out.append(svg_text(x + w / 2, first, lines[:1], weight="bold", fill=color, size=15 if kind == "band" else 13))
            if len(lines) > 1:
                out.append(svg_text(x + w / 2, first + LINE, lines[1:], fill=color))
    return "".join(out)


def label_point(pts, t):
    """Point at fraction t of the longest segment."""
    best = max(range(len(pts) - 1), key=lambda i: abs(pts[i + 1][0] - pts[i][0]) + abs(pts[i + 1][1] - pts[i][1]))
    (x1, y1), (x2, y2) = pts[best], pts[best + 1]
    return x1 + (x2 - x1) * t, y1 + (y2 - y1) * t


def svg_edge(edge, lang):
    pts, label = edge[2], text_of(edge[3], lang)
    opts = edge[4] if len(edge) > 4 else {}
    d = "M" + " L".join("%d,%d" % p for p in pts)
    color = opts.get("color", "#333333")
    out = ['<path d="%s" fill="none" stroke="%s" stroke-width="%s" marker-end="url(#arrow)"%s%s/>'
           % (d, color, "1.1" if "color" in opts else "1.5", ' marker-start="url(#arrow-start)"' if opts.get("both") else "",
              ' stroke-dasharray="6 4"' if opts.get("dashed") else "")]
    if label:
        if "at" in opts:
            lx, ly = opts["at"]
        else:
            lx, ly = label_point(pts, opts.get("t", 0.5))
            lx += opts.get("dx", 0)
            ly += opts.get("dy", 0)
        step = re.match(r"(\d+)\. (.*)", label)
        if step:
            number, label = step.group(1), step.group(2)
        width = len(label) * 6.7 + 10 + (20 if step else 0)
        out.append('<rect x="%.1f" y="%.1f" width="%.1f" height="18" rx="9" fill="#ffffff" stroke="#c4cad3" stroke-width="0.8"/>'
                   % (lx - width / 2, ly - 9, width))
        if step:
            out.append('<circle cx="%.1f" cy="%.1f" r="9" fill="#1f4e79"/>' % (lx - width / 2 + 9, ly))
            out.append(svg_text(lx - width / 2 + 9, ly + 4, [number], size=11, weight="bold", fill="#ffffff"))
            out.append(svg_text(lx + 10, ly + 4, [label], size=12))
        else:
            out.append(svg_text(lx, ly + 4, [label], size=12))
    return "".join(out)


def to_svg(diagram, lang):
    w, h = diagram["size"]
    out = ['<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" role="img" aria-label=%s>'
           % (w, h, w, h, quoteattr(text_of(diagram["title"], lang))),
           "<title>%s</title>" % escape(text_of(diagram["title"], lang)),
           '<defs><marker id="arrow" markerWidth="10" markerHeight="8" refX="9" refY="4" orient="auto"><path d="M0,0 L10,4 L0,8 z" fill="#333333"/></marker>'
           '<marker id="arrow-start" markerWidth="10" markerHeight="8" refX="1" refY="4" orient="auto"><path d="M10,0 L0,4 L10,8 z" fill="#333333"/></marker>'
           '<filter id="shadow" x="-5%" y="-5%" width="110%" height="120%"><feDropShadow dx="0" dy="2" stdDeviation="2.5" flood-color="#000000" flood-opacity="0.16"/></filter></defs>',
           '<rect width="%d" height="%d" fill="#fbfcfe"/>' % (w, h),
           svg_text(w / 2, 30, [text_of(diagram["title"], lang)], weight="bold", size=17)]
    out += [svg_node(n, lang) for n in diagram["nodes"] if n[1] in GROUPS]
    out += [svg_node(n, lang) for n in diagram["nodes"] if n[1] not in GROUPS]
    edges = [svg_edge(e, lang) for e in diagram["edges"]]
    out += edges
    out.append("</svg>")
    return "\n".join(out) + "\n"


def main():
    target = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), "..", "..", "docs", "diagrams")
    os.makedirs(target, exist_ok=True)
    variants = [(0, "")]
    labels = os.path.join(os.path.dirname(__file__), "labels.vi.json")
    if os.path.exists(labels):
        with open(labels, encoding="utf-8") as fh:
            TRANSLATIONS.update(json.load(fh))
        variants.append((1, ".vi"))
    for diagram in DIAGRAMS:
        used = ([diagram["title"]] + [n[6] for n in diagram["nodes"] if n[1] not in VERBATIM]
                + [e[3] for e in diagram["edges"] if e[3]])
        missing = [u for u in used if len(variants) > 1 and u not in TRANSLATIONS]
        if missing:
            sys.exit("missing translations in labels.vi.json: %r" % missing)
        for lang, suffix in variants:
            base = os.path.join(target, diagram["name"] + suffix)
            with open(base + ".drawio", "w", encoding="utf-8") as fh:
                fh.write(to_drawio(diagram, lang))
            with open(base + ".svg", "w", encoding="utf-8") as fh:
                fh.write(to_svg(diagram, lang))
            print("wrote", os.path.normpath(base) + ".{drawio,svg}")


if __name__ == "__main__":
    main()
