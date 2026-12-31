#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Generate and verify Tauri v2 RGBA PNG, Windows ICO, and macOS ICNS icons
for Kidea Imager and Kidea Desktop using pure Python stdlib (struct + zlib).
"""
from __future__ import annotations

import argparse
import pathlib
import struct
import sys
import zlib

ROOT = pathlib.Path(__file__).resolve().parent.parent
SRC_512 = ROOT / "web" / "public" / "android-chrome-512x512.png"
SRC_32 = ROOT / "web" / "public" / "favicon-32x32.png"
ICON_DIRS = (
    ROOT / "imager" / "src-tauri" / "icons",
    ROOT / "desktop" / "src-tauri" / "icons",
)
PNG_SIG = b"\x89PNG\r\n\x1a\n"


def _paeth(a: int, b: int, c: int) -> int:
    p = a + b - c
    pa = abs(p - a)
    pb = abs(p - b)
    pc = abs(p - c)
    if pa <= pb and pa <= pc:
        return a
    if pb <= pc:
        return b
    return c


def decode_rgba_png(data: bytes) -> tuple[int, int, bytearray]:
    if not data.startswith(PNG_SIG):
        raise ValueError("Invalid PNG signature")
    pos = 8
    width = height = 0
    idat_parts: list[bytes] = []
    while pos + 8 <= len(data):
        length, ctype = struct.unpack(">I4s", data[pos : pos + 8])
        pos += 8
        chunk = data[pos : pos + length]
        pos += length + 4  # skip CRC
        if ctype == b"IHDR":
            width, height, bit_depth, color_type, comp, filt, interlace = struct.unpack(
                ">IIBBBBB", chunk
            )
            if (bit_depth, color_type, comp, filt, interlace) != (8, 6, 0, 0, 0):
                raise ValueError(
                    f"Expected 8-bit non-interlaced RGBA PNG, got {(bit_depth, color_type, interlace)}"
                )
        elif ctype == b"IDAT":
            idat_parts.append(chunk)
        elif ctype == b"IEND":
            break
    if width <= 0 or height <= 0 or not idat_parts:
        raise ValueError("Incomplete PNG data")

    raw = zlib.decompress(b"".join(idat_parts))
    stride = width * 4
    expected = height * (stride + 1)
    if len(raw) != expected:
        raise ValueError(f"Unexpected decompressed PNG size: {len(raw)} != {expected}")

    out = bytearray(height * stride)
    bpp = 4
    in_off = 0
    for y in range(height):
        flt = raw[in_off]
        in_off += 1
        row_start = y * stride
        prev_start = (y - 1) * stride
        for x in range(stride):
            v = raw[in_off + x]
            a = out[row_start + x - bpp] if x >= bpp else 0
            b = out[prev_start + x] if y > 0 else 0
            c = out[prev_start + x - bpp] if (x >= bpp and y > 0) else 0
            if flt == 0:
                recon = v
            elif flt == 1:
                recon = (v + a) & 0xFF
            elif flt == 2:
                recon = (v + b) & 0xFF
            elif flt == 3:
                recon = (v + ((a + b) >> 1)) & 0xFF
            elif flt == 4:
                recon = (v + _paeth(a, b, c)) & 0xFF
            else:
                raise ValueError(f"Unsupported PNG filter type: {flt}")
            out[row_start + x] = recon
        in_off += stride
    return width, height, out


def downscale_rgba_box(
    width: int, height: int, pixels: bytearray, factor: int
) -> tuple[int, int, bytearray]:
    if width % factor != 0 or height % factor != 0:
        raise ValueError(f"Cannot box-downscale {width}x{height} by factor {factor}")
    nw, nh = width // factor, height // factor
    out = bytearray(nw * nh * 4)
    area = factor * factor
    for ny in range(nh):
        for nx in range(nw):
            r = g = b = a = 0
            for dy in range(factor):
                sy = ny * factor + dy
                row_off = sy * width * 4
                for dx in range(factor):
                    sx = nx * factor + dx
                    idx = row_off + sx * 4
                    r += pixels[idx]
                    g += pixels[idx + 1]
                    b += pixels[idx + 2]
                    a += pixels[idx + 3]
            dst = (ny * nw + nx) * 4
            out[dst] = (r + area // 2) // area
            out[dst + 1] = (g + area // 2) // area
            out[dst + 2] = (b + area // 2) // area
            out[dst + 3] = (a + area // 2) // area
    return nw, nh, out


def _png_chunk(ctype: bytes, payload: bytes) -> bytes:
    crc = zlib.crc32(ctype + payload) & 0xFFFFFFFF
    return struct.pack(">I", len(payload)) + ctype + payload + struct.pack(">I", crc)


def encode_rgba_png(width: int, height: int, pixels: bytearray) -> bytes:
    stride = width * 4
    rows = bytearray()
    for y in range(height):
        rows.append(0)  # Filter None
        start = y * stride
        rows.extend(pixels[start : start + stride])
    ihdr = struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0)
    idat = zlib.compress(bytes(rows), level=9)
    return PNG_SIG + _png_chunk(b"IHDR", ihdr) + _png_chunk(b"IDAT", idat) + _png_chunk(b"IEND", b"")


def build_ico(frames: list[tuple[int, bytes]]) -> bytes:
    # ICO header: reserved=0, type=1 (icon), count=len(frames)
    header = struct.pack("<HHH", 0, 1, len(frames))
    offset = 6 + 16 * len(frames)
    entries = bytearray()
    payloads = bytearray()
    for size, png_bytes in frames:
        dim = 0 if size >= 256 else size
        entries.extend(
            struct.pack("<BBBBHHII", dim, dim, 0, 0, 1, 32, len(png_bytes), offset)
        )
        payloads.extend(png_bytes)
        offset += len(png_bytes)
    return header + bytes(entries) + bytes(payloads)


def build_icns(chunks: list[tuple[bytes, bytes]]) -> bytes:
    body = bytearray()
    for ostype, png_bytes in chunks:
        if len(ostype) != 4:
            raise ValueError(f"Invalid ICNS OSType: {ostype!r}")
        body.extend(ostype)
        body.extend(struct.pack(">I", 8 + len(png_bytes)))
        body.extend(png_bytes)
    return b"icns" + struct.pack(">I", 8 + len(body)) + bytes(body)


def verify_png_file(path: pathlib.Path, exp_w: int, exp_h: int) -> None:
    if not path.is_file():
        raise AssertionError(f"Missing icon file: {path}")
    data = path.read_bytes()
    if not data.startswith(PNG_SIG) or len(data) < 33:
        raise AssertionError(f"Invalid PNG header: {path}")
    w, h, bd, ct, comp, filt, inter = struct.unpack(">IIBBBBB", data[16:29])
    if (w, h, bd, ct, comp, filt, inter) != (exp_w, exp_h, 8, 6, 0, 0, 0):
        raise AssertionError(
            f"Icon {path} mismatch: got {(w, h, bd, ct)}, expected {(exp_w, exp_h, 8, 6)}"
        )


def verify_icons() -> None:
    for icon_dir in ICON_DIRS:
        verify_png_file(icon_dir / "32x32.png", 32, 32)
        verify_png_file(icon_dir / "128x128.png", 128, 128)
        verify_png_file(icon_dir / "128x128@2x.png", 256, 256)
        verify_png_file(icon_dir / "icon.png", 512, 512)

        ico_path = icon_dir / "icon.ico"
        if not ico_path.is_file():
            raise AssertionError(f"Missing icon file: {ico_path}")
        ico = ico_path.read_bytes()
        if len(ico) < 22 or struct.unpack("<HHH", ico[:6]) != (0, 1, 2):
            raise AssertionError(f"Invalid ICO header: {ico_path}")

        icns_path = icon_dir / "icon.icns"
        if not icns_path.is_file():
            raise AssertionError(f"Missing icon file: {icns_path}")
        icns = icns_path.read_bytes()
        if len(icns) < 16 or icns[:4] != b"icns":
            raise AssertionError(f"Invalid ICNS magic: {icns_path}")
        declared_len = struct.unpack(">I", icns[4:8])[0]
        if declared_len != len(icns):
            raise AssertionError(f"ICNS length mismatch in {icns_path}: {declared_len} != {len(icns)}")
        for tag in (b"ic07", b"ic08", b"ic09"):
            if tag not in icns:
                raise AssertionError(f"Missing {tag!r} chunk in {icns_path}")


def generate_icons() -> None:
    if not SRC_512.is_file() or not SRC_32.is_file():
        raise FileNotFoundError(f"Source brand icons missing: {SRC_512}, {SRC_32}")
    png_512 = SRC_512.read_bytes()
    png_32 = SRC_32.read_bytes()

    w, h, pixels_512 = decode_rgba_png(png_512)
    if (w, h) != (512, 512):
        raise ValueError(f"Expected 512x512 source icon, got {w}x{h}")
    w32, h32, _ = decode_rgba_png(png_32)
    if (w32, h32) != (32, 32):
        raise ValueError(f"Expected 32x32 source icon, got {w32}x{h32}")

    w256, h256, pixels_256 = downscale_rgba_box(w, h, pixels_512, 2)
    w128, h128, pixels_128 = downscale_rgba_box(w, h, pixels_512, 4)

    png_256 = encode_rgba_png(w256, h256, pixels_256)
    png_128 = encode_rgba_png(w128, h128, pixels_128)
    ico_bytes = build_ico([(32, png_32), (256, png_256)])
    icns_bytes = build_icns([(b"ic07", png_128), (b"ic08", png_256), (b"ic09", png_512)])

    outputs = {
        "32x32.png": png_32,
        "128x128.png": png_128,
        "128x128@2x.png": png_256,
        "icon.png": png_512,
        "icon.ico": ico_bytes,
        "icon.icns": icns_bytes,
    }
    for icon_dir in ICON_DIRS:
        icon_dir.mkdir(parents=True, exist_ok=True)
        for name, content in outputs.items():
            (icon_dir / name).write_bytes(content)


def main() -> int:
    parser = argparse.ArgumentParser(description="Generate/verify Kidea Tauri v2 app icons")
    parser.add_argument("--check", action="store_true", help="Verify existing icon files without writing")
    args = parser.parse_args()
    if args.check:
        verify_icons()
        print("TAURI_ICONS_OK: 12 icon files verified (RGBA PNG + ICO + ICNS)")
        return 0
    generate_icons()
    verify_icons()
    print("TAURI_ICONS_GENERATED_OK: 12 icon files written and verified")
    return 0


if __name__ == "__main__":
    sys.exit(main())
