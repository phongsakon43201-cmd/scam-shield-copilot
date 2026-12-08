import liff from "@line/liff";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { initLiffIfConfigured } from "../lib/liff";

vi.mock("@line/liff", () => ({
  default: {
    init: vi.fn(),
    isInClient: vi.fn(),
  },
}));

describe("initLiffIfConfigured", () => {
  beforeEach(() => {
    vi.stubEnv("VITE_LIFF_ID", "");
    vi.clearAllMocks();
  });

  it("uses browser mode without initializing when no LIFF ID is configured", async () => {
    await expect(initLiffIfConfigured()).resolves.toEqual({
      initialized: false,
      inClient: false,
      mode: "browser",
    });
    expect(liff.init).not.toHaveBeenCalled();
  });

  it("initializes LIFF and returns the current client state when configured", async () => {
    vi.stubEnv("VITE_LIFF_ID", "1234567890-AbCdEfGh");
    vi.mocked(liff.init).mockResolvedValue(undefined);
    vi.mocked(liff.isInClient).mockReturnValue(true);

    await expect(initLiffIfConfigured()).resolves.toEqual({
      initialized: true,
      inClient: true,
      mode: "liff",
    });
    expect(liff.init).toHaveBeenCalledWith({ liffId: "1234567890-AbCdEfGh" });
  });

  it("falls back to browser mode when LIFF initialization fails", async () => {
    vi.stubEnv("VITE_LIFF_ID", "1234567890-AbCdEfGh");
    vi.mocked(liff.init).mockRejectedValue(new Error("LIFF unavailable"));

    await expect(initLiffIfConfigured()).resolves.toEqual({
      initialized: false,
      inClient: false,
      mode: "browser",
    });
  });
});
