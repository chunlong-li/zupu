#!/usr/bin/env python3
"""生成「左侧悬浮箭头」方案预览图（给属主确认造型用）。

产出：
  1-handle-variants.png  6 种箭头造型，按真实尺寸贴在屏幕左边缘（含完整造型对照）
  2-menu-mock.png        选定后在空白页上唤出原生菜单的样子（示意）
  3-add-app-mock.png     「添加应用」登录弹窗的样子（示意）
"""
import os
import re
from PIL import Image, ImageDraw, ImageFont, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
# DroidSansFallbackFull 只有汉字、DejaVu 只有西文 —— 按字符分段混排
FONT_CJK = "/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf"
FONT_LAT = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
FONT_LAT_B = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"

BG_PAGE = (247, 243, 236, 255)     # 族谱那套暖白底
EDGE = (214, 205, 190, 255)        # 设备边缘
INK = (43, 33, 24, 255)            # 主色（现有 App 顶栏色）
WHITE = (255, 255, 255, 255)
MUTED = (107, 114, 128, 255)
ACCENT = (47, 107, 255, 255)


def F(size, bold=False):
    return ImageFont.truetype(FONT_CJK, size)


_CJK = re.compile(r"[\u2e80-\u9fff\uff00-\uffef\u3000-\u303f\uff01-\uff60]")


def _runs(s):
    out = []
    for ch in s:
        kind = "cjk" if _CJK.match(ch) else "lat"
        if out and out[-1][0] == kind:
            out[-1][1] += ch
        else:
            out.append([kind, ch])
    return out


def text(d, xy, s, size=24, color=(17, 24, 39, 255), bold=False, anchor="la"):
    """汉字用 Droid、西文/数字用 DejaVu，按段混排；anchor 支持 l/m/r + a/m/s。"""
    s = str(s)
    runs = _runs(s)
    fonts = {}
    widths = []
    for kind, seg in runs:
        key = (kind, bold)
        if key not in fonts:
            if kind == "cjk":
                fonts[key] = ImageFont.truetype(FONT_CJK, size)
            else:
                fonts[key] = ImageFont.truetype(FONT_LAT_B if bold else FONT_LAT, size)
        widths.append(fonts[key].getlength(seg))
    total = sum(widths)
    x, y = xy
    if anchor[0] == "m":
        x -= total / 2
    elif anchor[0] == "r":
        x -= total
    if anchor[1] == "m":
        y -= size * 0.72
    elif anchor[1] == "s":
        y -= size * 1.0
    for (kind, seg), w in zip(runs, widths):
        f = fonts[(kind, bold)]
        if bold and kind == "cjk":
            d.text((x, y), seg, font=f, fill=color,
                   stroke_width=max(1, size // 30), stroke_fill=color)
        else:
            d.text((x, y), seg, font=f, fill=color)
        x += w


def chevron(d, cx, cy, s, color, w, direction=1, double=False):
    """箭形：direction=1 向右(›)，-1 向左(‹)。double=True 画两道。"""
    n = 2 if double else 1
    for i in range(n):
        ox = cx + (i * s * 1.15 - (s * 0.55 if n == 2 else 0)) * direction
        pts = [(ox - s * 0.38 * direction, cy - s),
               (ox + s * 0.42 * direction, cy),
               (ox - s * 0.38 * direction, cy + s)]
        d.line(pts, fill=color, width=w, joint="curve")
        for p in (pts[0], pts[2]):
            r = w / 2
            d.ellipse([p[0] - r, p[1] - r, p[0] + r, p[1] + r], fill=color)
        # 尖端圆角
        d.ellipse([pts[1][0] - w / 2, pts[1][1] - w / 2,
                   pts[1][0] + w / 2, pts[1][1] + w / 2], fill=color)


# ───────────────────────── 6 种造型 ─────────────────────────
# 全部以 dp 为单位描述（1dp = 1），绘制时按 scale 放大
VARIANTS = [
    dict(id="A", name="半圆吸边（D 形）",
         desc="26×56dp 胶囊，一半在屏幕外；最像「隐藏应用」的唤起把手",
         fill=INK, arrow=WHITE),
    dict(id="B", name="细竖条胶囊",
         desc="10×64dp 细条全贴边，存在感最弱，不挡内容",
         fill=INK, arrow=WHITE),
    dict(id="C", name="圆形半贴边",
         desc="44dp 圆，一半在外；最圆润，手指好按",
         fill=INK, arrow=WHITE),
    dict(id="D", name="极简漂浮箭头",
         desc="无底板，只有两道白箭头 + 阴影，最干净",
         fill=None, arrow=WHITE),
    dict(id="E", name="三角小旗",
         desc="尖端朝页面内的小三角，像书签角",
         fill=INK, arrow=WHITE),
    dict(id="F", name="圆角方块按钮",
         desc="44dp 圆角方块离边 6dp，不贴边、不裁切",
         fill=INK, arrow=WHITE),
]


def draw_shape(size, v, edge, cy, dp, shadow=True):
    """把一种造型画到 RGBA 图层（坐标已按 scale 放大）。edge/cy/dp 均为像素。"""
    layer = Image.new("RGBA", size, (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)
    vid = v["id"]
    fill = v["fill"]
    arrow = v["arrow"]

    if vid == "A":
        w, h = dp * 26, dp * 56
        box = [edge - w / 2, cy - h / 2, edge + w / 2, cy + h / 2]
        d.rounded_rectangle(box, radius=w / 2, fill=fill)
        chevron(d, edge + w * 0.22, cy, dp * 5.4, arrow, max(2, int(dp * 2.0)))
    elif vid == "B":
        w, h = dp * 10, dp * 64
        box = [edge, cy - h / 2, edge + w, cy + h / 2]
        d.rounded_rectangle(box, radius=w / 2, fill=fill)
        chevron(d, edge + w * 0.52, cy, dp * 4.2, arrow, max(2, int(dp * 1.7)))
    elif vid == "C":
        r = dp * 22
        d.ellipse([edge - r, cy - r, edge + r, cy + r], fill=fill)
        chevron(d, edge + r * 0.34, cy, dp * 5.6, arrow, max(2, int(dp * 2.1)))
    elif vid == "D":
        # 无底板：白色箭头 + 深色柔光，浅色页面上也看得清
        halo = Image.new("RGBA", size, (0, 0, 0, 0))
        hd = ImageDraw.Draw(halo)
        chevron(hd, edge + dp * 13, cy, dp * 8.0, (40, 30, 20, 210), max(3, int(dp * 4.1)), double=True)
        halo = halo.filter(ImageFilter.GaussianBlur(dp * 2.6))
        layer.alpha_composite(halo)
        chevron(d, edge + dp * 13, cy, dp * 7.2, arrow, max(2, int(dp * 2.6)), double=True)
    elif vid == "E":
        hw, hh = dp * 24, dp * 16
        pts = [(edge - dp * 2, cy - hh), (edge + hw, cy), (edge - dp * 2, cy + hh)]
        d.polygon(pts, fill=fill)
        # 圆一下三个角
        for p in pts:
            d.ellipse([p[0] - dp * 2, p[1] - dp * 2, p[0] + dp * 2, p[1] + dp * 2], fill=fill)
        chevron(d, edge + dp * 8, cy, dp * 4.2, arrow, max(2, int(dp * 1.7)))
    elif vid == "F":
        s = dp * 44
        box = [edge + dp * 6, cy - s / 2, edge + dp * 6 + s, cy + s / 2]
        d.rounded_rectangle(box, radius=s * 0.34, fill=fill)
        chevron(d, edge + dp * 6 + s * 0.56, cy, dp * 5.6, arrow, max(2, int(dp * 2.1)))

    if not shadow:
        return layer
    # 阴影：形状层模糊 + 下移
    sh = Image.new("RGBA", size, (0, 0, 0, 0))
    sh.paste(layer, (0, 0), layer)
    sh = sh.filter(ImageFilter.GaussianBlur(dp * 3.2))
    out = Image.new("RGBA", size, (0, 0, 0, 0))
    out.alpha_composite(sh, (0, int(dp * 2.5)))
    out.alpha_composite(layer)
    return out


# ───────────────────────── 方案总览图 ─────────────────────────
def sheet_variants():
    SS = 2                      # 超采样
    W, H = 1400, 1360
    img = Image.new("RGBA", (W * SS, H * SS), (255, 255, 255, 255))
    d = ImageDraw.Draw(img)

    text(d, (40 * SS, 28 * SS), "族谱 App · 左侧悬浮箭头方案", 34, (17, 24, 39, 255), bold=True)
    text(d, (40 * SS, 78 * SS), "按手机真实比例绘制（深色 #2B2118，白色箭头）。选一个字母告诉我即可。",
         19, MUTED)

    cw, ch = 660, 380
    x0, y0 = 40, 130
    for i, v in enumerate(VARIANTS):
        col, row = i % 2, i // 2
        cx, cy0 = (x0 + col * (cw + 30)) * SS, (y0 + row * (ch + 24)) * SS
        cw_, ch_ = cw * SS, ch * SS
        d.rounded_rectangle([cx, cy0, cx + cw_, cy0 + ch_], radius=18 * SS,
                            fill=(255, 255, 255, 255), outline=(229, 231, 235, 255),
                            width=2 * SS)
        text(d, (cx + 22 * SS, cy0 + 18 * SS), f"{v['id']} · {v['name']}", 24,
             (17, 24, 39, 255), bold=True)
        text(d, (cx + 22 * SS, cy0 + 56 * SS), v["desc"], 16, MUTED)

        # ── 真实尺寸：贴在页面左边缘，超出部分裁掉 ──
        strip = [int(cx + 26 * SS), int(cy0 + 92 * SS),
                 int(cx + 404 * SS), int(cy0 + 330 * SS)]
        d.rounded_rectangle(strip, radius=14 * SS, fill=BG_PAGE)
        # 页面里放几条内容占位
        for k in range(4):
            yy = strip[1] + (34 + k * 46) * SS
            d.rounded_rectangle([strip[0] + 70 * SS, yy, strip[0] + (300 - k * 34) * SS,
                                 yy + 16 * SS], radius=8 * SS, fill=(233, 226, 214, 255))
        # 设备边缘
        d.rectangle([strip[0], strip[1], strip[0] + 3 * SS, strip[3]], fill=EDGE)

        cy = (strip[1] + strip[3]) / 2
        layer = draw_shape(img.size, v, strip[0], cy, dp=1.15 * SS)
        mask = Image.new("L", img.size, 0)
        ImageDraw.Draw(mask).rounded_rectangle(strip, radius=14 * SS, fill=255)
        layer.putalpha(Image.composite(layer.getchannel("A"), Image.new("L", img.size, 0), mask))
        img.alpha_composite(layer)

        # ── 完整造型对照（1.5 倍，不裁切）──
        text(d, (cx + 430 * SS, cy0 + 100 * SS), "完整造型", 15, MUTED)
        thumb_edge = cx + 520 * SS
        layer2 = draw_shape(img.size, v, thumb_edge, cy + 12 * SS, dp=1.45 * SS)
        img.alpha_composite(layer2)
        text(d, (cx + 430 * SS, cy0 + 322 * SS), "← 左边是实际效果，右边是完整形状", 13, MUTED)

    img = img.resize((W, H), Image.LANCZOS).convert("RGB")
    img.save(os.path.join(HERE, "1-handle-variants.png"), quality=95)
    print("ok 1-handle-variants.png")


# ───────────────────────── 手机整屏示意 ─────────────────────────
APPS = [("族", "族谱系统", (139, 94, 60)), ("工", "记工", (47, 107, 255)),
        ("知", "家族知识库", (16, 185, 129)), ("游", "游戏厅", (245, 158, 11))]


def panel(d, x0, x1, y0, y1):
    d.rounded_rectangle([x0, y0, x1, y1], radius=0, fill=(43, 33, 24, 255))
    d.rounded_rectangle([x1 - 40, y0, x1 + 24, y1], radius=24, fill=(43, 33, 24, 255))


def blank_home(size=(760, 1520)):
    """空白的首页：只一行标题 + 一个添加按钮 + 常驻左侧箭头。"""
    W, H = size
    img = Image.new("RGBA", size, BG_PAGE)
    d = ImageDraw.Draw(img)
    text(d, (34, 24), "9:41", 20, INK, bold=True)
    text(d, (W - 34, 24), "5G  ▮▮▮", 15, MUTED, anchor="ra")

    text(d, (W / 2, 470), "春龙开源", 42, (58, 44, 30, 255), bold=True, anchor="ma")
    text(d, (W / 2, 544), "还没有应用", 20, MUTED, anchor="ma")
    text(d, (W / 2, 590), "点左侧箭头，或直接添加一个", 19, MUTED, anchor="ma")

    d.rounded_rectangle([W / 2 - 160, 660, W / 2 + 160, 722], radius=31,
                        fill=(47, 107, 255, 255))
    text(d, (W / 2, 691), "＋  添加应用", 21, WHITE, bold=True, anchor="mm")

    # 提示浮层（真实版可去掉）
    d.rounded_rectangle([W / 2 - 210, 1180, W / 2 + 210, 1268], radius=18,
                        fill=(255, 255, 255, 255), outline=(232, 226, 216, 255))
    text(d, (W / 2, 1204), "左侧箭头常驻，可拖动上下位置", 16, (90, 78, 64, 255), anchor="ma")
    text(d, (W / 2, 1232), "点一下唤出菜单 · 再点 ‹ 收起", 15, MUTED, anchor="ma")
    return img, d


def sheet_blank():
    W, H = 760, 1520
    img, d = blank_home((W, H))
    layer = draw_shape(img.size, VARIANTS[0], 40, 760, dp=2.0)
    img.alpha_composite(layer)
    text(d, (96, 742), "← 悬浮箭头（A 方案，仅示意）", 15, (120, 104, 86, 255))
    img.convert("RGB").save(os.path.join(HERE, "2-blank-home.png"), quality=95)
    print("ok 2-blank-home.png")


def sheet_menu():
    W, H = 760, 1520
    img, d = blank_home((W, H))
    # 遮罩
    dim = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(dim).rectangle([0, 0, W, H], fill=(17, 12, 6, 118))
    img.alpha_composite(dim)

    panel(d, 0, 486, 0, H)
    pw = 486
    text(d, (34, 66), "春龙开源", 31, (242, 233, 219, 255), bold=True)
    text(d, (34, 116), "我的应用", 14, (166, 152, 133, 255))
    d.line([34, 160, pw - 64, 160], fill=(74, 60, 45, 255), width=2)

    y = 190
    for ch, name, col in APPS:
        d.rounded_rectangle([26, y, pw - 46, y + 92], radius=16, fill=(54, 42, 31, 255))
        d.rounded_rectangle([44, y + 18, 100, y + 74], radius=14, fill=col + (255,))
        text(d, (72, y + 46), ch, 26, WHITE, bold=True, anchor="mm")
        text(d, (118, y + 30), name, 20, (242, 233, 219, 255), bold=True)
        text(d, (118, y + 60), "已登录 · 点按切换", 14, (166, 152, 133, 255))
        text(d, (pw - 70, y + 46), "›", 30, (166, 152, 133, 255), anchor="mm")
        y += 104

    d.line([34, y + 14, pw - 64, y + 14], fill=(74, 60, 45, 255), width=2)
    y += 36
    d.rounded_rectangle([26, y, pw - 46, y + 92], radius=16,
                        outline=(120, 104, 86, 255), width=2, fill=(47, 39, 30, 255))
    text(d, (60, y + 46), "＋", 30, ACCENT, anchor="mm", bold=True)
    text(d, (104, y + 30), "添加应用", 20, (242, 233, 219, 255), bold=True)
    text(d, (104, y + 60), "填地址，自动认出系统类型", 14, (166, 152, 133, 255))

    text(d, (34, H - 80), "长按箭头拖动 · 上滑关闭", 13, (120, 104, 86, 255))

    # 菜单打开时，箭头贴在面板右沿、朝左（点它收起）
    layer = draw_shape(img.size, VARIANTS[0], pw, 1010, dp=2.0)
    flip = layer.transpose(Image.FLIP_LEFT_RIGHT)
    flip = flip.crop((0, 0, W, H))
    img.alpha_composite(flip)

    text(d, (W - 240, H - 210), "菜单打开时箭头变 ‹", 14, (120, 104, 86, 255))
    text(d, (W - 240, H - 184), "点它收起，回到空白页", 14, (120, 104, 86, 255))

    img.convert("RGB").save(os.path.join(HERE, "3-menu-open.png"), quality=95)
    print("ok 3-menu-open.png")


def sheet_dialog():
    W, H = 760, 1520
    img, d = blank_home((W, H))
    dim = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(dim).rectangle([0, 0, W, H], fill=(17, 12, 6, 140))
    img.alpha_composite(dim)

    cw, ch = 620, 780
    x, y = (W - cw) // 2, (H - ch) // 2
    d.rounded_rectangle([x, y, x + cw, y + ch], radius=26, fill=(255, 255, 255, 255))
    text(d, (x + 40, y + 34), "添加应用", 27, (17, 24, 39, 255), bold=True)
    text(d, (x + 40, y + 78), "填服务器地址即可，账号密码按该系统自己校验", 15, MUTED)

    fields = [("服务器地址", "192.168.1.190:8080"), ("账号", "licheng"), ("密码", "••••••••")]
    fy = y + 128
    for label, val in fields:
        text(d, (x + 40, fy), label, 14, MUTED)
        d.rounded_rectangle([x + 40, fy + 26, x + cw - 40, fy + 98], radius=14,
                            fill=(247, 249, 252, 255), outline=(226, 232, 240, 255))
        text(d, (x + 62, fy + 62), val, 20, (17, 24, 39, 255), anchor="lm")
        fy += 118
    # 记住密码
    d.rounded_rectangle([x + 40, fy + 6, x + 66, fy + 32], radius=6,
                        fill=(47, 107, 255, 255))
    text(d, (x + 53, fy + 19), "✓", 15, WHITE, anchor="mm", bold=True)
    text(d, (x + 80, fy + 19), "记住密码", 17, (55, 65, 81, 255), anchor="lm")

    # 识别结果
    d.rounded_rectangle([x + 40, fy + 62, x + cw - 40, fy + 152], radius=14,
                        fill=(236, 253, 245, 255), outline=(167, 243, 208, 255))
    text(d, (x + 62, fy + 86), "✓ 已识别：族谱系统（1.x）", 17, (6, 95, 70, 255), bold=True)
    text(d, (x + 62, fy + 120), "端口 8080 · /api/auth/login 可用", 14, (6, 118, 87, 255))

    by = y + ch - 96
    d.rounded_rectangle([x + 40, by, x + 250, by + 62], radius=31, outline=(226, 232, 240, 255),
                        width=2)
    text(d, (x + 145, by + 31), "取消", 19, (55, 65, 81, 255), anchor="mm")
    d.rounded_rectangle([x + 274, by, x + cw - 40, by + 62], radius=31, fill=(47, 107, 255, 255))
    text(d, (x + 447, by + 31), "登录并添加", 19, WHITE, anchor="mm", bold=True)

    img.convert("RGB").save(os.path.join(HERE, "4-add-app.png"), quality=95)
    print("ok 4-add-app.png")


if __name__ == "__main__":
    sheet_variants()
    sheet_blank()
    sheet_menu()
    sheet_dialog()
