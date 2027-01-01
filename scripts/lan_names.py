#!/usr/bin/env python3
"""Finds the devices of the local network by ARP, then asks each for its name in every way worth considering for LANCensus.

It only reads: nothing is logged in to or changed. Python's standard library is all it needs, and root only for --dhcp.
"""
import argparse
import concurrent.futures
import contextlib
import gzip
import html
import ipaddress
import json
import os
import pathlib
import re
import socket
import ssl
import struct
import subprocess
import sys
import threading
import time

TIMEOUT = 2.0
A, PTR, TXT, SRV = 1, 12, 16, 33
SERVICES = [
    "_workstation", "_device-info", "_smb", "_ssh", "_sftp-ssh", "_http", "_ipp", "_printer", "_airplay", "_raop", "_googlecast", "_hap",
    "_companion-link", "_spotify-connect", "_esphomelib",
]


def clean(text, limit=48):
    """Names come from strangers: leave out control characters, which could drive the terminal, and what would break the table."""
    if isinstance(text, bytes):
        text = text.decode("utf-8", "replace")
    text = "".join(c if c.isprintable() else " " for c in text).replace("|", "/")
    text = " ".join(text.split())
    return text if len(text) <= limit else text[:limit - 1] + "…"


# --- ARP -------------------------------------------------------------------------------------------------------------------------

def ip_json(*args):
    return json.loads(subprocess.run(["ip", "-j", *args], check=True, capture_output=True, text=True).stdout or "[]")


def arp(interface, network, own):
    """Sends a packet to every address, so that the kernel has to ask for each by ARP, then reads who answered. This needs no root."""
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
        s.bind((own, 0))
        for ip in network.hosts():
            if str(ip) == own:
                continue
            with contextlib.suppress(OSError):
                s.sendto(b"", (str(ip), 9))
            time.sleep(0.004)
    time.sleep(9)  # the kernel takes up to 8 seconds to give up on an address that it knew before
    found = {}
    for n in ip_json("-4", "neigh", "show", "dev", interface):
        if "lladdr" in n and not {"FAILED", "INCOMPLETE"} & set(n.get("state", [])) and ipaddress.ip_address(n["dst"]) in network:
            found[n["dst"]] = n["lladdr"].upper()
    return dict(sorted(found.items(), key=lambda item: ipaddress.ip_address(item[0])))


def vendor_list():
    for folder in pathlib.Path(__file__).resolve().parents:
        path = folder / "backend/internal/vendors/vendors.txt.gz"
        if path.is_file():
            with gzip.open(path, "rt", encoding="utf-8") as f:
                return dict(line.rstrip("\n").split("\t", 1) for line in f if "\t" in line)
    return {}


def vendor(vendors, mac):
    digits = mac.replace(":", "").lower()
    if int(digits[1], 16) & 2:
        return "(private MAC)"
    return next((vendors[digits[:n]] for n in (9, 7, 6) if digits[:n] in vendors), "")


# --- DNS messages, which DNS, mDNS and LLMNR share -----------------------------------------------------------------------------------

def dns_query(names, qtype=PTR, recursive=False):
    message = os.urandom(2) + struct.pack(">HHHHH", 0x0100 if recursive else 0, len(names), 0, 0, 0)
    for name in names:
        message += b"".join(bytes([len(p)]) + p.encode() for p in name.split(".")) + b"\0" + struct.pack(">HH", qtype, 1)
    return message


def dns_name(data, at):
    """Reads a name, and returns its labels and where it ended."""
    labels, end = [], None
    for _ in range(128):  # a name that points at itself would never end
        size = data[at]
        if size & 0xC0 == 0xC0:
            end = end or at + 2
            at = (size & 0x3F) << 8 | data[at + 1]
        elif size == 0:
            return labels, end or at + 1
        else:
            labels.append(data[at + 1:at + 1 + size].decode("utf-8", "replace"))
            at += 1 + size
    raise ValueError("endless name")


def dns_records(data):
    """Yields each record's owner, type and value."""
    try:
        questions, *counts = struct.unpack(">4H", data[4:12])
        at = 12
        for _ in range(questions):
            at = dns_name(data, at)[1] + 4
        for _ in range(sum(counts)):
            owner, at = dns_name(data, at)
            kind, _, _, size = struct.unpack(">HHIH", data[at:at + 10])
            at += 10
            if kind == PTR:
                yield owner, kind, dns_name(data, at)[0]
            elif kind == SRV:
                yield owner, kind, dns_name(data, at + 6)[0]
            elif kind == TXT:
                parts, i = [], at
                while i < at + size:
                    parts.append(data[i + 1:i + 1 + data[i]].decode("utf-8", "replace"))
                    i += 1 + data[i]
                yield owner, kind, parts
            at += size
    except (IndexError, ValueError, struct.error):
        return


def reverse(ip):
    return ".".join(reversed(ip.split("."))) + ".in-addr.arpa"


def ask(message, server, port, sender=None, own=None, wait=TIMEOUT):
    """Sends one datagram, and returns the first answer from the sender (by default, the server)."""
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
        if own:
            s.setsockopt(socket.IPPROTO_IP, socket.IP_MULTICAST_IF, socket.inet_aton(own))
            s.setsockopt(socket.IPPROTO_IP, socket.IP_MULTICAST_TTL, 1 if port != 5353 else 255)
        s.sendto(message, (server, port))
        end = time.monotonic() + wait
        while (left := end - time.monotonic()) > 0:
            s.settimeout(left)
            data, source = s.recvfrom(9000)
            if source[0] == (sender or server):
                return data
    return b""


def ptr(data, ip):
    for owner, kind, value in dns_records(data):
        if kind == PTR and ".".join(owner).lower() == reverse(ip):
            return ".".join(value)
    return ""


# --- The ways to find a name ----------------------------------------------------------------------------------------------------------

def quiet(function):
    """No answer is the usual result, not a failure."""
    def call(*args):
        try:
            return function(*args) or ""
        except (OSError, ValueError, IndexError, OverflowError, struct.error):  # or nonsense
            return ""
    return call


@quiet
def dns(ip, net):
    for server in net["dns"]:
        try:
            if name := ptr(ask(dns_query([reverse(ip)], recursive=True), server, 53), ip):
                return name
        except OSError:
            continue
    return ""


@quiet
def router_dns(ip, net):
    return ptr(ask(dns_query([reverse(ip)], recursive=True), net["gateway"], 53), ip) if net["gateway"] else ""


@quiet
def mdns(ip, _net):
    return ptr(ask(dns_query([reverse(ip)]), ip, 5353), ip)


@quiet
def mdns_multicast(ip, net):
    return ptr(ask(dns_query([reverse(ip)]), "224.0.0.251", 5353, ip, net["own"]), ip)


@quiet
def mdns_services(ip, net):
    query = dns_query([s + "._tcp.local" for s in SERVICES])
    try:
        data = ask(query, ip, 5353)
    except OSError:
        data = b""
    if not any(True for _ in dns_records(data)):
        data = ask(query, "224.0.0.251", 5353, ip, net["own"])
    names = []
    for _, kind, value in dns_records(data):
        if kind == TXT:
            names += [v[3:] for v in value if v.startswith("fn=")]
        elif kind == SRV:
            names.append(".".join(value))
        elif kind == PTR and len(value) > 3:
            names.append(value[0])
    return ", ".join(dict.fromkeys(names))


@quiet
def llmnr(ip, _net):
    query = dns_query([reverse(ip)])
    try:
        if name := ptr(ask(query, ip, 5355, wait=1), ip):
            return name
    except OSError:
        pass
    with socket.create_connection((ip, 5355), TIMEOUT) as s:  # the standard wants TCP for a question to one machine
        s.sendall(struct.pack(">H", len(query)) + query)
        return ptr(s.recv(4096)[2:], ip)


@quiet
def netbios(ip, _net):
    query = os.urandom(2) + struct.pack(">HHHHH", 0, 1, 0, 0, 0) + b"\x20CK" + b"A" * 30 + b"\0" + struct.pack(">HH", 0x21, 1)
    data = ask(query, ip, 137)
    at = 12 + 34 + 10
    for i in range(data[at]):
        entry = data[at + 1 + 18 * i:at + 1 + 18 * (i + 1)]
        if len(entry) == 18 and entry[15] == 0 and not entry[16] & 0x80:  # the computer's own name, not its workgroup's
            return entry[:15].decode("cp437").strip()
    return ""


@quiet
def smb(ip, _net):
    """Starts a login as far as the server's greeting, which has its name, and leaves. No user name or password is sent."""
    def header(command, number):
        return b"\xfeSMB" + struct.pack("<HHIHHIIQIIQ16s", 64, 0, 0, command, 1, 0, 0, number, 0, 0, 0, b"")

    def send(s, message):
        s.sendall(struct.pack(">I", len(message)) + message)
        size = int.from_bytes(s.recv(4, socket.MSG_WAITALL)[1:], "big")
        return s.recv(min(size, 65536), socket.MSG_WAITALL)

    hello = b"NTLMSSP\0" + struct.pack("<II", 1, 0xA2088207) + bytes(16) + b"\x0a\x00\x00\x00\x00\x00\x00\x0f"
    with socket.create_connection((ip, 445), TIMEOUT) as s:
        send(s, header(0, 0) + struct.pack("<HHHHI16sQ", 36, 2, 1, 0, 0, os.urandom(16), 0) + struct.pack("<HH", 0x0202, 0x0210))
        data = send(s, header(1, 1) + struct.pack("<HBBIIHHQ", 25, 0, 1, 0, 0, 88, len(hello), 0) + hello)
    data = data[data.index(b"NTLMSSP\0\x02"):]
    size, _, at = struct.unpack("<HHI", data[40:48])
    names, end = {}, at + size
    while at < end:
        kind, size = struct.unpack("<HH", data[at:at + 4])
        if kind == 0:
            break
        names[kind] = data[at + 4:at + 4 + size].decode("utf-16-le", "replace").strip("\0")
        at += 4 + size
    return names.get(3) or names.get(1)  # its DNS name, or its NetBIOS name


@quiet
def upnp(ip, net):
    search = b'M-SEARCH * HTTP/1.1\r\nHOST: %s:1900\r\nMAN: "ssdp:discover"\r\nMX: 1\r\nST: upnp:rootdevice\r\n\r\n'
    try:
        data = ask(search % ip.encode(), ip, 1900)
    except OSError:
        data = b""
    data = data or ask(search % b"239.255.255.250", "239.255.255.250", 1900, ip, net["own"])
    place = re.search(rb"(?im)^location:\s*http://([\d.]+):(\d+)(/\S*)", data)
    if not place or place[1].decode() != ip:  # never follow a device to somewhere else
        return ""
    page = http_get(ip, int(place[2]), place[3].decode())
    name = re.search(rb"<friendlyName>([^<]*)", page)
    return html.unescape(name[1].decode("utf-8", "replace")) if name else ""


def http_get(ip, port, path="/", tls=False):
    with socket.create_connection((ip, port), TIMEOUT) as plain, (tls_context().wrap_socket(plain) if tls else plain) as s:
        s.sendall(f"GET {path} HTTP/1.0\r\nHost: {ip}\r\nConnection: close\r\n\r\n".encode())
        data, end = b"", time.monotonic() + 2 * TIMEOUT
        while len(data) < 65536 and time.monotonic() < end and (part := s.recv(8192)):
            data += part
        return data


def tls_context():
    context = ssl.create_default_context()
    context.check_hostname, context.verify_mode = False, ssl.CERT_NONE  # a device's certificate is nearly always its own
    return context


@quiet
def web_title(ip, _net):
    for port, tls in ((80, False), (443, True)):
        try:
            title = re.search(rb"(?is)<title[^>]*>(.*?)</title>", http_get(ip, port, tls=tls))
        except OSError:
            continue
        if title and title[1].strip():
            return html.unescape(title[1].decode("utf-8", "replace"))
    return ""


@quiet
def certificate(ip, _net):
    with socket.create_connection((ip, 443), TIMEOUT) as s, tls_context().wrap_socket(s) as t:
        der = t.getpeercert(binary_form=True)
    names = [der[m.end() + 2:m.end() + 2 + der[m.end() + 1]] for m in re.finditer(rb"\x06\x03\x55\x04\x03", der)]
    return names[-1].decode("utf-8", "replace") if names else ""  # the issuer's name is first, then its own


@quiet
def ssh_banner(ip, _net):
    with socket.create_connection((ip, 22), TIMEOUT) as s:
        s.settimeout(TIMEOUT)
        return s.recv(255).split(b"\n")[0].decode("utf-8", "replace")


# Each way, whether it gives a real host name, and what it is
WAYS = {
    "DNS": (dns, True, "What LANCensus does now: a reverse lookup at this machine's DNS servers"),
    "Router DNS": (router_dns, True, "The same, but asking the router directly"),
    "mDNS": (mdns, True, "Reverse lookup sent to the device itself, UDP 5353"),
    "mDNS multicast": (mdns_multicast, True, "The same, sent to the mDNS group"),
    "mDNS services": (mdns_services, False, "Names of what it offers: Chromecast, AirPlay, printers, ..."),
    "LLMNR": (llmnr, True, "Windows' older mDNS, and systemd-resolved, port 5355"),
    "NetBIOS": (netbios, True, "Windows and Samba, UDP 137"),
    "SMB": (smb, True, "The greeting of a Windows or Samba file server, TCP 445, without logging in"),
    "UPnP": (upnp, False, "The friendly name of TVs, speakers, routers and consoles, UDP 1900"),
    "Web title": (web_title, False, "The title of its web page, TCP 80 or 443"),
    "Certificate": (certificate, False, "The name in its HTTPS certificate, TCP 443"),
    "SSH banner": (ssh_banner, False, "Not a name, but often shows the system, TCP 22"),
}
DHCP = "Host name that a device sends when it joins the network, heard passively"


def listen_dhcp(s, heard, until):
    """Hears the broadcasts of devices that join the network, which have the host name that they'd like to be known by."""
    while (left := until - time.monotonic()) > 0:
        s.settimeout(left)
        try:
            packet = s.recv(4096)
            udp = packet[(packet[0] & 15) * 4:]
            if packet[9] != 17 or struct.unpack(">H", udp[2:4])[0] != 67 or udp[8] != 1:
                continue
            boot = udp[8:]
            mac, at, options = boot[28:34].hex(":").upper(), 240, {}
            while at < len(boot) and boot[at] != 255:
                if boot[at] == 0:
                    at += 1
                    continue
                options[boot[at]] = boot[at + 2:at + 2 + boot[at + 1]]
                at += 2 + boot[at + 1]
            name = options.get(12) or options.get(81, b"")[3:]
            print(f"  DHCP: {mac} calls itself {clean(name) or '(nothing)'}", file=sys.stderr)
            if name:
                heard[mac] = clean(name)
        except (OSError, IndexError, struct.error):
            continue


def table(rows):
    widths = [max(len(row[i]) for row in rows) for i in range(len(rows[0]))]
    lines = ["| " + " | ".join(cell.ljust(w) for cell, w in zip(row, widths, strict=True)) + " |" for row in rows]
    lines.insert(1, "|" + "|".join("-" * (w + 2) for w in widths) + "|")
    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("-i", "--interface", help="default: the one of the default route")
    parser.add_argument("--dhcp", type=int, default=0, metavar="SECONDS", help="also listen for devices that join the network meanwhile (needs root)")
    parser.add_argument("-o", "--output", default=str(pathlib.Path(__file__).resolve().with_name("lan_names.json")), help="where to save the results")
    options = parser.parse_args()

    routes = ip_json("-4", "route", "show", "default")
    interface = options.interface or (routes[0]["dev"] if routes else sys.exit("There is no default route: name an interface with -i"))
    addresses = [a for one in ip_json("-4", "addr", "show", "dev", interface) for a in one.get("addr_info", []) if a["family"] == "inet"]
    if not addresses:
        sys.exit(f"{interface} has no IPv4 address")
    own = addresses[0]["local"]
    network = ipaddress.ip_network(f"{own}/{addresses[0]['prefixlen']}", strict=False)
    if network.prefixlen < 22:
        sys.exit(f"{network} is too large for this script: it takes a /22 or smaller")
    settings = [line.split() for line in pathlib.Path("/etc/resolv.conf").read_text(encoding="utf-8").splitlines()]
    servers = [w[1] for w in settings if len(w) > 1 and w[0] == "nameserver" and ":" not in w[1]]
    net = {"own": own, "dns": servers, "gateway": next((r.get("gateway") for r in routes if r["dev"] == interface), None)}

    heard, listener = {}, None
    if options.dhcp:
        try:
            s = socket.socket(socket.AF_PACKET, socket.SOCK_DGRAM, socket.htons(0x0800))
            s.bind((interface, 0x0800))
        except PermissionError:
            sys.exit("--dhcp needs root: run it with sudo")
        listener = threading.Thread(target=listen_dhcp, args=(s, heard, time.monotonic() + options.dhcp), daemon=True)
        listener.start()
        print(f"Listening for DHCP for {options.dhcp} s: reconnect or restart a device now to hear its name", file=sys.stderr)

    print(f"ARP on {interface}, {network} ...", file=sys.stderr)
    devices = arp(interface, network, own)
    print(f"{len(devices)} devices answered. Asking them for names ...", file=sys.stderr)
    with concurrent.futures.ThreadPoolExecutor(48) as pool:
        asked = {(ip, way): pool.submit(WAYS[way][0], ip, net) for ip in devices for way in WAYS}
        found = {ip: {way: name for way in WAYS if (name := clean(asked[ip, way].result()))} for ip in devices}
    if listener:
        print("Waiting for the rest of the DHCP time ...", file=sys.stderr)
        listener.join()
        for ip, mac in devices.items():
            if mac in heard:
                found[ip]["DHCP"] = heard[mac]

    vendors = vendor_list()
    ways = {way: (hostname, about) for way, (_, hostname, about) in WAYS.items()} | ({"DHCP": (True, DHCP)} if options.dhcp else {})
    used = [way for way in ways if any(way in names for names in found.values())]
    print("\n## Devices\n")
    print(table([["IP", "MAC", "Vendor", *used]] + [
        [ip, mac, clean(vendor(vendors, mac), 24), *(found[ip].get(way, "") for way in used)] for ip, mac in devices.items()]))
    unnamed = [ip for ip in devices if "DNS" not in found[ip]]
    print(f"\n## Ways\n\n{len(devices)} devices, {len(unnamed)} of them without a name from DNS, which is all that LANCensus asks now\n")
    print(table([["Way", "Answers", "Adds to DNS", "Host name", "What it is"]] + [
        [way, str(sum(way in names for names in found.values())), str(sum(way in found[ip] for ip in unnamed)), "yes" if hostname else "no", about]
        for way, (hostname, about) in ways.items()]))
    strangers = {mac: name for mac, name in heard.items() if mac not in devices.values()}
    if strangers:
        print("\nHeard by DHCP, but not found by ARP: " + ", ".join(f"{mac} {name}" for mac, name in strangers.items()))
    result = [{"ip": ip, "mac": mac, "vendor": vendor(vendors, mac), "names": found[ip]} for ip, mac in devices.items()]
    pathlib.Path(options.output).write_text(json.dumps({"devices": result, "dhcp": heard}, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(f"\nSaved to {options.output}", file=sys.stderr)


if __name__ == "__main__":
    main()
