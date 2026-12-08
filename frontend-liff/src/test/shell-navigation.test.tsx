import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { App, SETUP_COMPLETE_STORAGE_KEY } from "../App";
import { apiClient, clearAuthToken } from "../api/client";

const FORBIDDEN_JARGON = ["SSE", "SQS", "E.164", "JWT", "Redis", "MongoDB"];

function assertNoTechnicalJargon(container: HTMLElement) {
  const text = container.textContent ?? "";
  for (const term of FORBIDDEN_JARGON) {
    expect(text).not.toContain(term);
  }
}

describe("Hybrid Navigation Shell", () => {
  beforeEach(() => {
    window.localStorage.clear();
    window.history.replaceState({}, "", "/");
    clearAuthToken();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it.each(["/", "/welcome"])("shows the public landing page at %s and starts Setup 1 from its CTA", async (path) => {
    window.history.replaceState({}, "", path);
    render(<App />);

    expect(screen.getByRole("heading", { name: /ปกป้องคนที่คุณรักจากสายหลอกลวง/ })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "ตัวอย่างเสียงแจ้งเตือน" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "ราคาโปร่งใส" })).toBeInTheDocument();
    expect(screen.getByRole("form", { name: "ลงทะเบียนรับข่าวสาร" })).toBeInTheDocument();
    expect(screen.queryByText(/ขั้นตอนที่ 1 จาก 2/)).not.toBeInTheDocument();

    await userEvent.setup().click(screen.getAllByRole("button", { name: /เริ่มทดลองฟรี 14 วัน/ })[0]);
    expect(window.location.pathname).toBe("/setup");
    expect(screen.getByText("ขั้นตอนที่ 1 จาก 2")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /ขั้นตอนที่ 1:/ })).toBeInTheDocument();
  });

  it("guides new households from Landing -> Setup 1 -> 2 and into the 3-Tab Home Shell", async () => {
    const user = userEvent.setup();
    const { container } = render(<App initialSetupComplete={false} />);

    expect(screen.getByRole("heading", { name: /ปกป้องคนที่คุณรักจากสายหลอกลวง/ })).toBeInTheDocument();
    await user.click(screen.getAllByRole("button", { name: /เริ่มทดลองฟรี 14 วัน/ })[0]);

    // Step 1: OnboardingScreen (no bottom nav yet)
    expect(screen.getByText("ขั้นตอนที่ 1 จาก 2")).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: /ขั้นตอนที่ 1: ยืนยันตัวตนและสร้างเสียงเตือนของคุณ/ }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "เมนูหลัก" })).not.toBeInTheDocument();
    assertNoTechnicalJargon(container);

    // Advance 1 -> 2: SeniorsScreen
    await user.click(screen.getByRole("button", { name: /ถัดไป: ตั้งค่าเบอร์ผู้สูงอายุ/ }));
    expect(screen.getByText("ขั้นตอนที่ 2 จาก 2")).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: /ขั้นตอนที่ 2: เบอร์ผู้สูงอายุและปุ่มโทรด่วนเลข 1/ }),
    ).toBeInTheDocument();
    assertNoTechnicalJargon(container);

    // Complete setup -> 3-Tab Home Shell landing on Live Alerts
    await user.click(screen.getByRole("button", { name: /เริ่มใช้งานหน้าเฝ้าระวัง/ }));
    expect(window.localStorage.getItem(SETUP_COMPLETE_STORAGE_KEY)).toBe("true");

    act(() => {
      window.history.replaceState({}, "", "/");
      window.dispatchEvent(new PopStateEvent("popstate"));
    });

    const nav = screen.getByRole("navigation", { name: "เมนูหลัก" });
    expect(nav).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "เฝ้าระวัง" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.getByRole("heading", { name: /สายนี้ปกติ ปลอดภัย/ })).toBeInTheDocument();
    assertNoTechnicalJargon(container);

    // Switch to ผู้สูงอายุ tab
    await user.click(screen.getByRole("button", { name: "ผู้สูงอายุ" }));
    expect(screen.getByRole("button", { name: "ผู้สูงอายุ" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(
      screen.getByRole("heading", { name: /เบอร์ผู้สูงอายุและคู่มือปุ่มโทรด่วน/ }),
    ).toBeInTheDocument();
    assertNoTechnicalJargon(container);

    // Switch to เสียงและโควตา tab
    await user.click(screen.getByRole("button", { name: "เสียงและโควตา" }));
    expect(screen.getByRole("button", { name: "เสียงและโควตา" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(
      screen.getByRole("heading", { name: /เสียงเตือนและโควตาการดูแลรายเดือน/ }),
    ).toBeInTheDocument();
    assertNoTechnicalJargon(container);
  });

  it.each(["/?alert=1", "/?tab=alerts", "/#alerts", "/welcome?alert=1", "/welcome#alerts"])(
    "bypasses Guided Setup and lands directly on เฝ้าระวัง for LINE deep-link %s",
    (url) => {
      window.history.replaceState({}, "", url);
      const { container } = render(<App />);

      expect(screen.queryByText(/ขั้นตอนที่ 1 จาก 2/)).not.toBeInTheDocument();
      expect(screen.getByRole("navigation", { name: "เมนูหลัก" })).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "เฝ้าระวัง" })).toHaveAttribute(
        "aria-current",
        "page",
      );
      expect(screen.getByRole("link", { name: /โทรหาท่านทันที/ })).toBeInTheDocument();
      assertNoTechnicalJargon(container);
    },
  );

  it.each(["/?checkout=success", "/?checkout=cancel", "/welcome?checkout=success"])(
    "lands directly on เสียงและโควตา for Stripe return query %s",
    (url) => {
      window.history.replaceState({}, "", url);
      const { container } = render(<App />);

      expect(screen.getByRole("navigation", { name: "เมนูหลัก" })).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "เสียงและโควตา" })).toHaveAttribute(
        "aria-current",
        "page",
      );
      expect(
        screen.getByRole("heading", { name: /เสียงเตือนและโควตาการดูแลรายเดือน/ }),
      ).toBeInTheDocument();
      assertNoTechnicalJargon(container);
    },
  );

  it.each(["/", "/welcome"])("opens Home for a returning household at %s", (path) => {
    window.history.replaceState({}, "", path);
    window.localStorage.setItem(SETUP_COMPLETE_STORAGE_KEY, "true");
    render(<App />);

    expect(screen.queryByRole("heading", { name: /ปกป้องคนที่คุณรักจากสายหลอกลวง/ })).not.toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "เมนูหลัก" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "เฝ้าระวัง" })).toHaveAttribute("aria-current", "page");
  });

  it("routes /admin/pilot to the authenticated founder dashboard", async () => {
    window.history.replaceState({}, "", "/admin/pilot");
    vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response("{}", { status: 401 }));

    render(<App initialSetupComplete />);

    expect(await screen.findByRole("heading", { name: "เข้าสู่ระบบผู้ดูแลโครงการ" })).toBeInTheDocument();
  });

  it("sends credentials: include and hits Swagger-aligned paths in apiClient", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(
        JSON.stringify({
          guardian_id: "g-1",
          month_key: "2026-12",
          used_seconds: 600,
          limit_seconds: 1500,
          grace_max_seconds: 300,
          used_minutes: 10,
          limit_minutes: 25,
          percent_used: 40,
          in_grace_eligible: false,
          plan_tier: "free",
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    );

    const quota = await apiClient.getGuardianQuota();
    expect(quota.limit_minutes).toBe(25);
    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/v1/guardian/quota",
      expect.objectContaining({
        method: "GET",
        credentials: "include",
      }),
    );
    expect(apiClient.getAlertsStreamUrl()).toBe(
      "http://localhost:8080/v1/guardian/alerts/stream",
    );
  });
});
