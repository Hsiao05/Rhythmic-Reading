#!/usr/bin/env python3
"""
Pure-Python Apple macOS .app bundle ad-hoc code signer (equivalent to
`codesign --force --sign - --timestamp=none <App.app>`).

Why this exists:
- Go's linker emits a stub linker-signed signature (`CS_ADHOC | CS_LINKER_SIGNED`,
  ident='a.out', nSpecialSlots=0) on darwin/arm64, and NO LC_CODE_SIGNATURE at
  all on darwin/amd64.
- Modern macOS AMFI / SecStaticCodeCheckValidity rejects `.app` bundles that lack
  a proper bundle CodeDirectory (matching CFBundleIdentifier, Info.plist slot -1,
  Requirements slot -2, and Contents/_CodeSignature/CodeResources slot -3),
  reporting the bundle as damaged ("已损坏").
- This script seals Contents/_CodeSignature/CodeResources and writes a standards-
  compliant v0x20400 SuperBlob + CodeDirectory (CS_ADHOC = 0x2) into the main
  Mach-O executable, updating __LINKEDIT and LC_CODE_SIGNATURE cleanly for both
  arm64 (16 KiB VM page) and amd64 (4 KiB VM page).
"""

import hashlib
import os
import plistlib
import struct
import sys

MH_MAGIC_64 = 0xFEEDFACF
LC_SEGMENT_64 = 0x19
LC_CODE_SIGNATURE = 0x1D

CPU_TYPE_X86_64 = 0x01000007
CPU_TYPE_ARM64 = 0x0100000C

CSMAGIC_REQUIREMENTS = 0xFADE0C01
CSMAGIC_CODEDIRECTORY = 0xFADE0C02
CSMAGIC_EMBEDDED_SIGNATURE = 0xFADE0CC0

CSSLOT_CODEDIRECTORY = 0
CSSLOT_REQUIREMENTS = 2

CS_ADHOC = 0x00000002
CS_HASHTYPE_SHA256 = 2
CS_EXECSEG_MAIN_BINARY = 0x1

PAGE_SIZE_BITS = 12
PAGE_SIZE = 1 << PAGE_SIZE_BITS  # 4096 bytes for code signing pages


def align_up(val: int, align: int) -> int:
    return (val + align - 1) & ~(align - 1)


def build_code_resources(contents_dir: str, exec_name: str) -> bytes:
    """Create standard Apple CodeResources v2 XML plist for Contents/."""
    files_v1 = {}
    files_v2 = {}

    for root, _, filenames in os.walk(contents_dir):
        for fn in sorted(filenames):
            full = os.path.join(root, fn)
            rel = os.path.relpath(full, contents_dir).replace(os.sep, "/")
            if rel == "Info.plist":
                continue
            if rel == f"MacOS/{exec_name}":
                continue
            if rel.startswith("_CodeSignature/"):
                continue
            with open(full, "rb") as f:
                raw = f.read()
            sha1 = hashlib.sha1(raw).digest()
            sha256 = hashlib.sha256(raw).digest()
            files_v1[rel] = sha1
            files_v2[rel] = {"hash": sha1, "hash2": sha256}

    plist_obj = {
        "files": files_v1,
        "files2": files_v2,
        "rules": {
            "^Resources/": True,
            "^Resources/.*\\.lproj/": {"optional": True, "weight": 1000.0},
            "^Resources/.*\\.lproj/locversion.plist$": {"omit": True, "weight": 1100.0},
            "^Resources/Base\\.lproj/": {"weight": 1010.0},
            "^version.plist$": True,
        },
        "rules2": {
            ".*\\.dSYM($|/)": {"weight": 11.0},
            "^(.*/)?\\.DS_Store$": {"omit": True, "weight": 2000.0},
            "^(Frameworks|SharedFrameworks|PlugIns|Plug-ins|XPCServices|Helpers|MacOS|Library/(Automator|Spotlight|LoginItems))/": {
                "nested": True,
                "weight": 10.0,
            },
            "^.*": True,
            "^Info\\.plist$": {"omit": True, "weight": 20.0},
            "^PkgInfo$": {"omit": True, "weight": 20.0},
            "^Resources/": {"weight": 20.0},
            "^Resources/.*\\.lproj/": {"optional": True, "weight": 1000.0},
            "^Resources/.*\\.lproj/locversion.plist$": {"omit": True, "weight": 1100.0},
            "^Resources/Base\\.lproj/": {"weight": 1010.0},
            "^[^/]+$": {"nested": True, "weight": 10.0},
            "^embedded\\.provisionprofile$": {"weight": 20.0},
            "^version\\.plist$": {"weight": 20.0},
        },
    }
    return plistlib.dumps(plist_obj, fmt=plistlib.FMT_XML, sort_keys=True)


def build_superblob(
    macho_prefix: bytes,
    ident: str,
    text_off: int,
    text_size: int,
    info_plist_bytes: bytes,
    code_resources_bytes: bytes,
) -> bytes:
    code_limit = len(macho_prefix)
    n_code_slots = (code_limit + PAGE_SIZE - 1) // PAGE_SIZE
    n_special_slots = 3  # -1: Info.plist, -2: Requirements, -3: CodeResources

    # Empty internal requirements blob (CSMAGIC_REQUIREMENTS, length=12, count=0)
    req_blob = struct.pack(">III", CSMAGIC_REQUIREMENTS, 12, 0)

    ident_bytes = ident.encode("utf-8") + b"\x00"
    cd_header_size = 88  # CodeDirectory v0x20400 (13*4 + 4 + 4*8)
    ident_offset = cd_header_size
    hash_offset = ident_offset + len(ident_bytes) + n_special_slots * 32

    # Special slots stored in reverse order right before hash_offset:
    # slot -3 (CSSLOT_RESOURCEDIR), slot -2 (CSSLOT_REQUIREMENTS), slot -1 (CSSLOT_INFOSLOT)
    h_resources = hashlib.sha256(code_resources_bytes).digest()
    h_requirements = hashlib.sha256(req_blob).digest()
    h_info = hashlib.sha256(info_plist_bytes).digest()
    special_hashes = h_resources + h_requirements + h_info

    code_hashes = bytearray()
    for i in range(n_code_slots):
        chunk = macho_prefix[i * PAGE_SIZE : (i + 1) * PAGE_SIZE]
        code_hashes.extend(hashlib.sha256(chunk).digest())

    cd_len = hash_offset + len(code_hashes)
    cd_header = struct.pack(
        ">IIIIIIIII4BIIIIQQQQ",
        CSMAGIC_CODEDIRECTORY,
        cd_len,
        0x00020400,  # version 2.4.0 (execSeg*)
        CS_ADHOC,  # ad-hoc bundle signature (NOT CS_LINKER_SIGNED)
        hash_offset,
        ident_offset,
        n_special_slots,
        n_code_slots,
        code_limit,
        32,  # hashSize (SHA-256)
        CS_HASHTYPE_SHA256,
        0,  # platform
        PAGE_SIZE_BITS,
        0,  # spare2
        0,  # scatterOffset
        0,  # teamOffset
        0,  # spare3
        0,  # codeLimit64 (0 when < 4 GiB)
        text_off,  # execSegBase
        text_size,  # execSegLimit
        CS_EXECSEG_MAIN_BINARY,  # execSegFlags
    )
    assert len(cd_header) == cd_header_size
    cd_blob = cd_header + ident_bytes + special_hashes + bytes(code_hashes)
    assert len(cd_blob) == cd_len

    # SuperBlob with 2 entries: CodeDirectory (slot 0) + Requirements (slot 2)
    sb_header_size = 12 + 2 * 8
    cd_off = sb_header_size
    req_off = cd_off + len(cd_blob)
    sb_len = req_off + len(req_blob)

    superblob = (
        struct.pack(">III", CSMAGIC_EMBEDDED_SIGNATURE, sb_len, 2)
        + struct.pack(">II", CSSLOT_CODEDIRECTORY, cd_off)
        + struct.pack(">II", CSSLOT_REQUIREMENTS, req_off)
        + cd_blob
        + req_blob
    )
    assert len(superblob) == sb_len
    return superblob


def sign_app_bundle(app_path: str) -> None:
    contents_dir = os.path.join(app_path, "Contents")
    info_path = os.path.join(contents_dir, "Info.plist")
    with open(info_path, "rb") as f:
        info_bytes = f.read()
    info = plistlib.loads(info_bytes)
    exec_name = info["CFBundleExecutable"]
    bundle_id = info["CFBundleIdentifier"]
    exec_path = os.path.join(contents_dir, "MacOS", exec_name)

    # 1. Generate Contents/_CodeSignature/CodeResources
    cs_dir = os.path.join(contents_dir, "_CodeSignature")
    os.makedirs(cs_dir, exist_ok=True)
    code_res_bytes = build_code_resources(contents_dir, exec_name)
    with open(os.path.join(cs_dir, "CodeResources"), "wb") as f:
        f.write(code_res_bytes)

    # 2. Load Mach-O 64-bit executable
    with open(exec_path, "rb") as f:
        data = bytearray(f.read())

    magic, cputype, cpusubtype, filetype, ncmds, sizeofcmds, flags, reserved = struct.unpack_from("<IIIIIIII", data, 0)
    if magic != MH_MAGIC_64:
        raise RuntimeError(f"Unsupported Mach-O magic {hex(magic)} in {exec_path}")

    vm_page = 16384 if cputype == CPU_TYPE_ARM64 else 4096

    off = 32
    linkedit_cmd_off = None
    linkedit_fileoff = 0
    text_off = 0
    text_size = 0
    cs_cmd_off = None
    cs_dataoff = None
    cs_datasize = None
    min_sect_off = 1 << 60

    for _ in range(ncmds):
        cmd, cmdsize = struct.unpack_from("<II", data, off)
        if cmd == LC_SEGMENT_64:
            segname = data[off + 8 : off + 24].rstrip(b"\x00").decode("ascii", "replace")
            vmaddr, vmsize, fileoff, filesize, maxprot, initprot, nsects, segflags = struct.unpack_from(
                "<QQQQIIII", data, off + 24
            )
            if segname == "__TEXT":
                text_off = fileoff
                text_size = filesize
            elif segname == "__LINKEDIT":
                linkedit_cmd_off = off
                linkedit_fileoff = fileoff
            soff = off + 72
            for _s in range(nsects):
                s_offset = struct.unpack_from("<I", data, soff + 48)[0]
                if 0 < s_offset < min_sect_off:
                    min_sect_off = s_offset
                soff += 80
        elif cmd == LC_CODE_SIGNATURE:
            cs_cmd_off = off
            cs_dataoff, cs_datasize = struct.unpack_from("<II", data, off + 8)
        off += cmdsize

    if linkedit_cmd_off is None:
        raise RuntimeError("Missing __LINKEDIT segment")

    # Strip previous LC_CODE_SIGNATURE payload if it sits at EOF
    if cs_cmd_off is not None:
        if cs_dataoff + cs_datasize == len(data):
            del data[cs_dataoff:]
        else:
            raise RuntimeError("Existing LC_CODE_SIGNATURE is not at end of file")
    else:
        # Insert a new 16-byte LC_CODE_SIGNATURE load command in the Mach-O header
        header_end = 32 + sizeofcmds
        if header_end + 16 > min_sect_off:
            raise RuntimeError(f"Not enough Mach-O header padding ({min_sect_off - header_end} bytes)")
        cs_cmd_off = header_end
        ncmds += 1
        sizeofcmds += 16
        struct.pack_into("<II", data, 16, ncmds, sizeofcmds)

    # Pad code payload to 16-byte boundary before signature
    code_limit = align_up(len(data), 16)
    if code_limit > len(data):
        data.extend(b"\x00" * (code_limit - len(data)))

    # Predict exact SuperBlob length (depends only on code_limit, ident, special slots)
    dummy_sb = build_superblob(bytes(data), bundle_id, text_off, text_size, info_bytes, code_res_bytes)
    sig_size = len(dummy_sb)

    # Patch LC_CODE_SIGNATURE and __LINKEDIT BEFORE computing final page hashes!
    struct.pack_into("<IIII", data, cs_cmd_off, LC_CODE_SIGNATURE, 16, code_limit, sig_size)

    new_total_size = code_limit + sig_size
    new_linkedit_filesize = new_total_size - linkedit_fileoff
    new_linkedit_vmsize = align_up(new_linkedit_filesize, vm_page)
    # In segment_command_64: vmaddr(+24), vmsize(+32), fileoff(+40), filesize(+48)
    struct.pack_into("<Q", data, linkedit_cmd_off + 32, new_linkedit_vmsize)
    struct.pack_into("<Q", data, linkedit_cmd_off + 48, new_linkedit_filesize)

    # Compute final SuperBlob over the finalized Mach-O prefix
    final_sb = build_superblob(bytes(data), bundle_id, text_off, text_size, info_bytes, code_res_bytes)
    assert len(final_sb) == sig_size

    data.extend(final_sb)
    with open(exec_path, "wb") as f:
        f.write(data)

    arch_label = "arm64" if cputype == CPU_TYPE_ARM64 else "amd64"
    print(
        f"Ad-hoc bundle signed ({arch_label}): {app_path} "
        f"[ident={bundle_id}, codeLimit={code_limit}, sig={sig_size} B, CodeResources={len(code_res_bytes)} B]"
    )


if __name__ == "__main__":
    if len(sys.argv) != 2:
        print(f"Usage: {sys.argv[0]} <path/to/App.app>", file=sys.stderr)
        sys.exit(2)
    sign_app_bundle(sys.argv[1])
