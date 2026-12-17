#!/usr/bin/env python3
"""半透明版左侧悬浮箭头（玻璃/磨砂/渐变），给属主二次确认。

产出：
  5-handle-translucent.png  6 种半透明做法，浅色页 + 深色页各贴一次
  6-translucent-context.png 真实内容页上并排对比（最常选的 4 种）
"""
import os
from PIL import Image, ImageDraw, ImageFilter

from make_handles import chevron, text, BG_PAGE, INK, WHITE, MUTED, ACCENT

HERE = os.path.dirname(os.path.abspath(__file__))

DARK_PAGE = (27, 27, 31, 255)
DARK_BAR = (44, 44, 51, 255)

# 6 种半透明做法
STYLES = [
    dict(id="G", name="深色半透明（55%）",
         desc="最稳：亮页深页都看得清，不像纯黑那么压",
         kind="rrect", w=26, h=58, fill=(43, 33, 24, 145), arrow=WHITE, frost=False),
    dict(id="H", name="毛玻璃 / 磨砂",
         desc="把背后页面糊掉再透上来，最像 iOS 那种质感",
         kind="rrect", w=26, h=58, fill=None, arrow=WHITE, frost=True,
         tint=(255, 255, 255, 26), dim=(0, 0, 0, 42), arrow_halo=True),
    dict(id="I", name="白色半透明（65%）",
         desc="浅色页面最干净；深色页上会有点浮",
         kind="rrect", w=26, h=58, fill=(255, 255, 255, 175), arrow=(43, 33, 24, 235), frost=False),
    dict(id="J", name="渐变淡出",
         desc="贴边更透、外侧更实，像影子融进屏幕边",
         kind="rrect", w=26, h=58, fill="grad", arrow=WHITE, frost=False),
    dict(id="K", name="半透明 + 外发光",
         desc="球体带一圈柔光，暗色 app 里最显眼",
         kind="rrect", w=26, h=58, fill=(43, 33, 24, 140), arrow=WHITE, frost=False, glow=True),
    dict(id="L", name="只箭头 + 柔光（无底板）",
         desc="最轻，等于两道半透明箭头浮在边上",
         kind="none", w=0, h=0, fill=None, arrow=(255, 255, 255, 225), frost=False),
]


def prims(v, edge, cy, dp):
    """返回形状几何（供 mask 用）。"""
    k = v["kind"]
    if k == "none":
        return None
    w, h = dp * v["w"], dp * v["h"]
    box = [edge - w / 2, cy - h / 2, edge + w / 2, cy + h / 2]
    return ("rrect", box, w / 2)


def shape_mask(size, v, edge, cy, dp):
    m = Image.new("L", size, 0)
    md = ImageDraw.Draw(m)
    p = prims(v, edge, cy, dp)
    if p is None:
        return m
    _, box, r = p
    md.rounded_rectangle(box, radius=r, fill=255)
    return m


def draw_handle(canvas, v, edge, cy, dp):
    W, H = canvas.size
    mask = shape_mask((W, H), v, edge, cy, dp)

    if v["kind"] == "none":
        halo = Image.new("RGBA", (W, H), (0, 0, 0, 0))
        hd = ImageDraw.Draw(halo)
        chevron(hd, edge + dp * 13, cy, dp * 8.0, (20, 14, 8, 190), max(3, int(dp * 4.0)), double=True)
        canvas.alpha_composite(halo.filter(ImageFilter.GaussianBlur(dp * 3.0)))
        chevron(ImageDraw.Draw(canvas), edge + dp * 13, cy, dp * 7.4, v["arrow"],
                max(2, int(dp * 2.7)), double=True)
        return canvas

    fill = v["fill"]
    if v.get("glow"):
        glow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
        glow.paste(Image.new("RGBA", (W, H), (255, 255, 255, 80)), (0, 0), mask)
        canvas.alpha_composite(glow.filter(ImageFilter.GaussianBlur(dp * 7)))

    # 投影（半透明底也要一点，不然贴边会飘）
    sh = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    sh.paste(Image.new("RGBA", (W, H), (0, 0, 0, 95)), (0, 0), mask)
    canvas.alpha_composite(sh.filter(ImageFilter.GaussianBlur(dp * 3.0)), (0, int(dp * 2.2)))

    if v.get("frost"):
        blurred = canvas.filter(ImageFilter.GaussianBlur(dp * 9))
        canvas.paste(blurred, (0, 0), mask)
        canvas.paste(Image.new("RGBA", (W, H), v["tint"]), (0, 0), mask)
        canvas.paste(Image.new("RGBA", (W, H), v["dim"]), (0, 0), mask)
    elif fill == "grad":
        g = Image.new("RGBA", (W, H), (0, 0, 0, 0))
        gd = ImageDraw.Draw(g)
        p = prims(v, edge, cy, dp)
        box = p[1]
        x0, x1 = box[0], box[2]
        steps = 60
        for i in range(steps):
            xa = x0 + (x1 - x0) * i / steps
            xb = x0 + (x1 - x0) * (i + 1) / steps + 1
            a = int(70 + (205 - 70) * i / (steps - 1))
            gd.rectangle([xa, box[1], xb, box[3]], fill=(43, 33, 24, a))
        g.putalpha(Image.composite(g.getchannel("A"), Image.new("L", (W, H), 0), mask))
        canvas.alpha_composite(g)
    else:
        canvas.paste(Image.new("RGBA", (W, H), fill), (0, 0), mask)

    # 一道很淡的高光边，玻璃感的关键
    d = ImageDraw.Draw(canvas)
    p = prims(v, edge, cy, dp)
    _, box, r = p
    edge_col = (255, 255, 255, 70) if not v.get("white_arrow") else (255, 255, 255, 70)
    d.rounded_rectangle(box, radius=r, outline=edge_col, width=max(1, int(dp * 1.2)))

    acx = edge + (box[2] - edge) * 0.52
    if v.get("arrow_halo"):
        halo = Image.new("RGBA", (W, H), (0, 0, 0, 0))
        chevron(ImageDraw.Draw(halo), acx, cy, dp * 5.9, (30, 22, 14, 150),
                max(3, int(dp * 3.2)))
        canvas.alpha_composite(halo.filter(ImageFilter.GaussianBlur(dp * 1.8)))
        d = ImageDraw.Draw(canvas)
    chevron(d, acx, cy, dp * 5.2, v["arrow"], max(2, int(dp * 2.0)))
    return canvas


def strip_page(size, dark=False, seed=0):
    img = Image.new("RGBA", size, DARK_PAGE if dark else BG_PAGE)
    d = ImageDraw.Draw(img)
    W, H = size
    bar = DARK_BAR if dark else (233, 226, 214, 255)
    txt = (200, 200, 210, 255) if dark else (120, 108, 92, 255)
    d.rounded_rectangle([W * 0.10, 26, W * 0.66, 46], radius=10, fill=bar)
    for k in range(4):
        y = 78 + k * 44
        d.rounded_rectangle([W * 0.06, y, W * 0.82 - k * 22, y + 14], radius=7, fill=bar)
    return img, d


def sheet_styles():
    SS = 2
    W, H = 1400, 1460
    img = Image.new("RGBA", (W * SS, H * SS), (255, 255, 255, 255))
    d = ImageDraw.Draw(img)
    text(d, (40 * SS, 26 * SS), "左侧悬浮箭头 · 半透明版", 34, (17, 24, 39, 255), bold=True)
    text(d, (40 * SS, 74 * SS), "左：浅色页面　右：深色页面　（按手机真实比例，深色 #2B2118 + 白箭头）",
         19, MUTED)

    cw, ch = 660, 388
    x0, y0 = 40, 126
    for i, v in enumerate(STYLES):
        col, row = i % 2, i // 2
        cx, cy0 = (x0 + col * (cw + 30)) * SS, (y0 + row * (ch + 22)) * SS
        d.rounded_rectangle([cx, cy0, cx + cw * SS, cy0 + ch * SS], radius=18 * SS,
                            fill=(255, 255, 255, 255), outline=(229, 231, 235, 255), width=2 * SS)
        text(d, (cx + 22 * SS, cy0 + 16 * SS), f"{v['id']} · {v['name']}", 24, (17, 24, 39, 255), bold=True)
        text(d, (cx + 22 * SS, cy0 + 52 * SS), v["desc"], 15, MUTED)

        for j, dark in enumerate((False, True)):
            sx = int(cx + (26 + j * 312) * SS)
            sy = int(cy0 + 82 * SS)
            sw, sh = int(292 * SS), int(286 * SS)
            page, _ = strip_page((sw, sh), dark=dark)
            img.paste(page, (sx, sy))
            # 设备边缘
            d.rectangle([sx, sy, sx + 3 * SS, sy + sh], fill=(150, 140, 126, 255) if not dark else (60, 60, 68, 255))
            # 裁剪出「屏幕」再贴回去
            screen = img.crop((sx, sy, sx + sw, sy + sh))
            layer = screen.copy()
            draw_handle(layer, v, 0, sh / 2, dp=1.9 * SS)
            mask = Image.new("L", (sw, sh), 0)
            ImageDraw.Draw(mask).rounded_rectangle([0, 0, sw - 1, sh - 1], radius=10 * SS, fill=255)
            img.paste(layer, (sx, sy), mask)
            text(d, (sx + 12 * SS, sy + sh - 26 * SS), "深色页" if dark else "浅色页", 13,
                 (150, 150, 160, 255) if dark else (150, 140, 126, 255))

    img = img.resize((W, H), Image.LANCZOS).convert("RGB")
    img.save(os.path.join(HERE, "5-handle-translucent.png"), quality=95)
    print("ok 5-handle-translucent.png")


def sheet_context():
    """两块真机大小的屏：浅色 app（G）+ 深色 app（H），看出半透明在真实内容上的样子。"""
    W, H = 780, 950
    canvas = Image.new("RGBA", (W, H), (255, 255, 255, 255))
    cd = ImageDraw.Draw(canvas)
    text(cd, (24, 18), "半透明箭头在真实页面上的样子", 26, (17, 24, 39, 255), bold=True)
    text(cd, (24, 56), "左：浅色应用（族谱/记工这类）　右：深色应用（游戏厅这类）", 15, MUTED)

    for idx, (v, dark) in enumerate([(STYLES[0], False), (STYLES[1], True)]):
        Wp, Hp = 366, 760
        x, y = 24 + idx * 372, 96
        page = Image.new("RGBA", (Wp, Hp), DARK_PAGE if dark else BG_PAGE)
        pd = ImageDraw.Draw(page)
        bar = DARK_BAR if dark else (255, 255, 255, 255)
        line = (58, 58, 66, 255) if dark else (236, 230, 220, 255)
        fg = (226, 226, 234, 255) if dark else (17, 24, 39, 255)
        sub = (150, 150, 162, 255) if dark else (120, 108, 92, 255)

        text(pd, (18, 18), "9:41", 13, fg, bold=True)
        title = "游戏厅" if dark else "记工 · 今日"
        text(pd, (18, 56), title, 22, fg, bold=True)
        if dark:
            # 深色：封面格子
            for r in range(3):
                for c in range(2):
                    bx, by = 18 + c * 168, 100 + r * 176
                    pd.rounded_rectangle([bx, by, bx + 156, by + 160], radius=12,
                                         fill=(58, 46, 32, 255), outline=line)
                    text(pd, (bx + 12, by + 118), "游戏 " + str(r * 2 + c + 1), 12, (200, 190, 172, 255))
        else:
            for k in range(4):
                by = 100 + k * 150
                pd.rounded_rectangle([14, by, Wp - 14, by + 128], radius=14,
                                     fill=(255, 255, 255, 255), outline=line)
                text(pd, (30, by + 22), ["龙湖工地", "安置房二期", "厂房改造", "河堤加固"][k], 16, fg, bold=True)
                text(pd, (30, by + 56), "木工 8 人 · 已结算", 12, sub)
                pd.rounded_rectangle([Wp - 92, by + 78, Wp - 34, by + 110], radius=16, fill=(240, 245, 255, 255))
                text(pd, (Wp - 63, by + 94), "查看", 12, ACCENT, anchor="mm")

        layer = page.copy()
        draw_handle(layer, v, 0, Hp * 0.52, dp=2.0)
        # 屏幕圆角裁一下
        mask = Image.new("L", (Wp, Hp), 0)
        ImageDraw.Draw(mask).rounded_rectangle([0, 0, Wp - 1, Hp - 1], radius=26, fill=255)
        canvas.paste(layer, (x, y), mask)
        cd.rounded_rectangle([x, y, x + Wp, y + Hp], radius=26, outline=(214, 214, 220, 255), width=2)
        text(cd, (x + 10, y + Hp + 12), f"{v['id']} · {v['name']}", 15, (90, 78, 64, 255), bold=True)
        text(cd, (x + 10, y + Hp + 36), "深色应用" if dark else "浅色应用", 13, MUTED)

    canvas.convert("RGB").save(os.path.join(HERE, "6-translucent-context.png"), quality=95)
    print("ok 6-translucent-context.png")


if __name__ == "__main__":
    sheet_styles()
    sheet_context()
