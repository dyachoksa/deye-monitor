"""One read-only diagnostic pass. Requires Python 3 and mbpoll."""
import argparse
import ipaddress
import re
import subprocess
import sys
import time
from datetime import datetime


def read(host, start, count):
    cmd = ["mbpoll", "-m", "tcp", "-p", "502", "-a", "1", "-0", "-1",
           "-t", "4", "-r", str(start), "-c", str(count), "-o", "3", host]
    result = subprocess.run(cmd, capture_output=True, text=True, timeout=8)
    if result.returncode:
        raise ValueError((result.stderr or result.stdout).strip()[-250:] or "mbpoll failed")
    values = {int(k): int(v) for k, v in re.findall(
        r"(?m)^\s*\[(\d+)\]:\s*(-?\d+)\s*$", result.stdout)}
    if any(i not in values for i in range(start, start + count)):
        raise ValueError("Incomplete reply: " + result.stdout[-150:])
    return [values[i] for i in range(start, start + count)]


def describe(start, values):
    v = values[0]
    if start == 588:
        return f"Battery SOC: {v}%" if 0 <= v <= 100 else "Battery SOC: out of range"
    if start == 653:
        return f"Load: {v - 65536 if v >= 32768 else v} W"
    if start == 552:
        return "Grid relay: " + ("closed" if v & 4 else "open")
    return "Grid voltage: " + "  ".join(
        f"L{i}={x / 10:.1f} V" for i, x in enumerate(values, 1))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("logger", type=ipaddress.IPv4Address)
    args = parser.parse_args()
    print("Modbus TCP | unit 1 | provisional Deye three-phase mapping")
    failed = False
    for start, count in [(588, 1), (653, 1), (552, 1), (598, 3)]:
        try:
            values = read(str(args.logger), start, count)
            print(datetime.now().astimezone().isoformat(timespec="seconds"),
                  describe(start, values), f"(raw @{start}: {values})", flush=True)
        except FileNotFoundError:
            sys.exit("mbpoll is required")
        except (ValueError, subprocess.TimeoutExpired) as error:
            print(f"@{start}: unavailable ({error})", file=sys.stderr)
            failed = True
        if start != 598:
            time.sleep(0.5)
    return int(failed)


if __name__ == "__main__":
    sys.exit(main())
