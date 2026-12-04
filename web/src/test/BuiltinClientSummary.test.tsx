import { describe, expect, it } from "vitest";
import { builtinClientSummary, type Builtin } from "../pages/DownloadClients";

const base: Builtin = {
  present: true,
  enabled: true,
  state: "running",
  revision: 1,
  peer_port: 6881,
  active_jobs: 0,
  name: "Built-in qBittorrent",
};

describe("builtinClientSummary", () => {
  it("reports a running built-in client", () => {
    const summary = builtinClientSummary(base);
    expect(summary.label).toBe("Running");
    expect(summary.color).toBe("green");
  });

  it("reports a turned-off client when the saved flag is off", () => {
    const summary = builtinClientSummary({
      ...base,
      enabled: false,
      state: "stopped",
    });
    expect(summary.label).toBe("Turned off");
    expect(summary.color).toBe("gray");
    expect(summary.detail).toMatch(/Downloads do not use it/);
  });

  it("does not claim the client is available when it is absent", () => {
    const summary = builtinClientSummary({
      ...base,
      present: false,
      enabled: false,
      state: "stopped",
    });
    expect(summary.label).toBe("Not available in this installation");
    expect(summary.color).toBe("gray");
    expect(summary.detail).toMatch(/does not include the built-in/);
  });

  it("surfaces the daemon message when it needs attention", () => {
    const summary = builtinClientSummary({
      ...base,
      state: "failed",
      message: "qBittorrent did not answer within 40 seconds.",
    });
    expect(summary.label).toBe("Needs attention");
    expect(summary.color).toBe("red");
    expect(summary.detail).toContain(
      "qBittorrent did not answer within 40 seconds.",
    );
  });

  it("explains an enabled client that is not running", () => {
    const summary = builtinClientSummary({
      ...base,
      state: "stopped",
      message: "The VPN kill switch is on and the tunnel is down.",
    });
    expect(summary.label).toBe("Enabled, stopped");
    expect(summary.detail).toContain(
      "The VPN kill switch is on and the tunnel is down.",
    );
  });

  it("does not treat an unknown state as stopped", () => {
    const summary = builtinClientSummary({ ...base, state: "paused" });
    expect(summary.label).toBe("Status unavailable");
    expect(summary.color).toBe("gray");
    expect(summary.detail).toContain("paused");
  });
});
