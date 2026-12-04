import { describe, expect, it } from "vitest";
import { formatBytes, formatTimestamp, releaseBytes } from "../ui/format";

describe("byte formatting", () => {
  it("shares one binary core between formatBytes and releaseBytes", () => {
    expect(formatBytes(1536)).toBe("1.5 KiB");
    expect(releaseBytes(1536)).toBe(formatBytes(1536));
    expect(formatBytes(2 * 1024 ** 3)).toBe("2 GiB");
    expect(releaseBytes(2 * 1024 ** 3)).toBe("2 GiB");
  });

  it("keeps one decimal for fractional sizes", () => {
    expect(formatBytes(1.5 * 1024 ** 3)).toBe("1.5 GiB");
    expect(releaseBytes(1.5 * 1024 ** 3)).toBe("1.5 GiB");
    expect(formatBytes(953.7 * 1024 ** 2)).toBe("953.7 MiB");
  });

  it("keeps zero and unknown sizes honest", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(null)).toBe("0 B");
    expect(releaseBytes(0)).toBe("Size unknown");
    expect(releaseBytes(-1)).toBe("Size unknown");
  });

  it("honours a requested precision for formatted bytes", () => {
    expect(formatBytes(1536, 0)).toBe("2 KiB");
  });
});

describe("timestamp formatting", () => {
  it("returns a dash for an unset timestamp", () => {
    expect(formatTimestamp(0)).toBe("—");
    expect(formatTimestamp(null)).toBe("—");
  });

  it("renders an explicit local date and time", () => {
    const rendered = formatTimestamp(1700000000);
    expect(rendered).toContain("2023");
    expect(rendered).toContain(":");
  });
});
