import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { GuardianQuotaSummary } from "../api/client";
import { clearAuthToken } from "../api/client";
import { QuotaScreen } from "../features/quota/QuotaScreen";
import { quotaNavigation } from "../features/quota/navigation";

const FORBIDDEN_JARGON = [
  "SSE",
  "SQS",
  "E.164",
  "JWT",
  "Redis",
  "MongoDB",
  "FairUseQuota",
];

function assertNoTechnicalJargon(container: HTMLElement) {
  const text = container.textContent ?? "";
  for (const term of FORBIDDEN_JARGON) {
    expect(text).not.toContain(term);
  }
}

function makeQuota(overrides: Partial<GuardianQuotaSummary> = {}): GuardianQuotaSummary {
  return {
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
    ...overrides,
  };
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("Screen 4: QuotaScreen (Layout A Guided Stack)", () => {
  beforeEach(() => {
    window.history.replaceState({}, "", "/");
    clearAuthToken();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("fetches GET /v1/guardian/quota on mount and renders normal (< 80%) state with primary navy bar and no Grace Protection box even when in_grace_eligible is true", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse(
          makeQuota({
            used_minutes: 12,
            limit_minutes: 25,
            percent_used: 48,
            in_grace_eligible: true,
          }),
        ),
      );

    const { container } = render(<QuotaScreen />);

    await waitFor(() => {
      expect(screen.getByText("12 / 25 นาที")).toBeInTheDocument();
    });

    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/v1/guardian/quota",
      expect.objectContaining({
        method: "GET",
        credentials: "include",
      }),
    );

    const progressBar = screen.getByRole("progressbar");
    expect(progressBar).toHaveAttribute("aria-valuenow", "48");

    const fill = container.querySelector(".bar-fill");
    expect(fill).not.toBeNull();
    expect(fill).not.toHaveClass("warn");
    expect(fill).not.toHaveClass("danger");
    expect(fill).toHaveStyle({ width: "48%" });

    expect(screen.getByText(/ใช้งานได้ตามปกติ/)).toBeInTheDocument();
    expect(screen.queryByText(/\+5 นาทีคุ้มครองต่อเนื่องจนจบสาย/)).not.toBeInTheDocument();
    assertNoTechnicalJargon(container);
  });

  it("renders amber warning state when usage is >= 80% and < 100% recommending Plus 60-minute plan and showing Grace Protection when eligible", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse(
        makeQuota({
          used_minutes: 21,
          limit_minutes: 25,
          percent_used: 84,
          in_grace_eligible: true,
        }),
      ),
    );

    const { container } = render(<QuotaScreen />);

    await waitFor(() => {
      expect(screen.getByText("21 / 25 นาที")).toBeInTheDocument();
    });

    const fill = container.querySelector(".bar-fill");
    expect(fill).toHaveClass("warn");
    expect(fill).not.toHaveClass("danger");
    expect(fill).toHaveStyle({ width: "84%" });

    expect(screen.getByText(/80%/)).toBeInTheDocument();
    expect(screen.getByText(/แนะนำอัปเกรดเป็นแพ็กเกจ Plus 60 นาที/)).toBeInTheDocument();
    expect(screen.getByText(/\+5 นาทีคุ้มครองต่อเนื่องจนจบสาย/)).toBeInTheDocument();
    assertNoTechnicalJargon(container);
  });

  it("renders crimson exhausted state (>= 100%) with plain-Thai +5 minute Grace Protection explainer", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse(
        makeQuota({
          used_seconds: 1500,
          used_minutes: 25,
          limit_minutes: 25,
          percent_used: 100,
          in_grace_eligible: true,
        }),
      ),
    );

    const { container } = render(<QuotaScreen />);

    await waitFor(() => {
      expect(screen.getByText("25 / 25 นาที")).toBeInTheDocument();
    });

    const fill = container.querySelector(".bar-fill");
    expect(fill).toHaveClass("danger");
    expect(fill).toHaveStyle({ width: "100%" });

    expect(screen.getByText(/\+5 นาทีคุ้มครองต่อเนื่องจนจบสาย/)).toBeInTheDocument();
    expect(
      screen.getByText(/หากยังคุยสายค้างอยู่ ระบบยังคุ้มครองต่อให้ฟรีอีก \+5 นาทีจนจบสาย ไม่ตัดสายกลางคัน/),
    ).toBeInTheDocument();
    assertNoTechnicalJargon(container);
  });

  it("triggers POST /v1/billing/checkout with plus_60 and redirects to checkout_url on 1-tap upgrade", async () => {
    const user = userEvent.setup();
    const redirectSpy = vi
      .spyOn(quotaNavigation, "redirectTo")
      .mockImplementation(() => {});

    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(jsonResponse(makeQuota()))
      .mockResolvedValueOnce(
        jsonResponse({
          checkout_url: "https://checkout.stripe.com/c/pay/cs_test_plus60",
          session_id: "cs_test_plus60",
          plan: "plus_60",
        }),
      );

    const { container } = render(<QuotaScreen />);

    await waitFor(() => {
      expect(screen.getByText("10 / 25 นาที")).toBeInTheDocument();
    });

    const upgradeButton = screen.getByRole("button", { name: /อัปเกรดเป็น Plus 60 นาที/ });
    expect(upgradeButton).toHaveClass("btn", "btn-primary");
    await user.click(upgradeButton);

    await waitFor(() => {
      expect(redirectSpy).toHaveBeenCalledWith(
        "https://checkout.stripe.com/c/pay/cs_test_plus60",
      );
    });

    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      "http://localhost:8080/v1/billing/checkout",
      expect.objectContaining({
        method: "POST",
        credentials: "include",
        body: JSON.stringify({ plan: "plus_60" }),
      }),
    );
    assertNoTechnicalJargon(container);
  });

  it("handles ?checkout=success by refetching GET /v1/guardian/quota and showing calm Thai confirmation banner", async () => {
    window.history.replaceState({}, "", "/?checkout=success");

    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse(
        makeQuota({
          used_minutes: 10,
          limit_minutes: 60,
          limit_seconds: 3600,
          percent_used: 17,
          plan_tier: "plus_60",
        }),
      ),
    );

    const { container } = render(<QuotaScreen />);

    expect(
      screen.getByText(/ชำระเงินเรียบร้อยแล้ว ระบบกำลังอัปเดตโควตาของคุณ/),
    ).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText("10 / 60 นาที")).toBeInTheDocument();
    });

    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/v1/guardian/quota",
      expect.objectContaining({ method: "GET" }),
    );
    assertNoTechnicalJargon(container);
  });

  it("handles ?checkout=cancel by refetching GET /v1/guardian/quota and showing calm Thai retry banner", async () => {
    window.history.replaceState({}, "", "/?checkout=cancel");

    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(jsonResponse(makeQuota({ used_minutes: 20, limit_minutes: 25, percent_used: 80 })));

    const { container } = render(<QuotaScreen />);

    expect(
      screen.getByText(
        /ยกเลิกการชำระเงิน โควตาเดิมของคุณยังใช้งานได้ตามปกติ คุณสามารถลองใหม่ได้ทุกเมื่อ/,
      ),
    ).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText("20 / 25 นาที")).toBeInTheDocument();
    });

    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/v1/guardian/quota",
      expect.objectContaining({ method: "GET" }),
    );
    assertNoTechnicalJargon(container);
  });

  it("renders optional voice profile button and invokes onOpenVoiceSettings when clicked", async () => {
    const user = userEvent.setup();
    const onOpenVoiceSettings = vi.fn();
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(jsonResponse(makeQuota()));

    const { container } = render(
      <QuotaScreen onOpenVoiceSettings={onOpenVoiceSettings} />,
    );

    const voiceButton = screen.getByRole("button", { name: "จัดการเสียงเตือนของฉัน" });
    expect(voiceButton).toHaveClass("btn", "btn-outline");

    await user.click(voiceButton);
    expect(onOpenVoiceSettings).toHaveBeenCalledTimes(1);
    assertNoTechnicalJargon(container);
  });

  it("shows a calm Thai error message if checkout fails without crashing", async () => {
    const user = userEvent.setup();
    const redirectSpy = vi
      .spyOn(quotaNavigation, "redirectTo")
      .mockImplementation(() => {});

    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(jsonResponse(makeQuota()))
      .mockResolvedValueOnce(
        jsonResponse({ error: "billing unavailable" }, 503),
      );

    const { container } = render(<QuotaScreen />);

    await waitFor(() => {
      expect(screen.getByText("10 / 25 นาที")).toBeInTheDocument();
    });

    await user.click(screen.getByRole("button", { name: /อัปเกรดเป็น Plus 60 นาที/ }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeInTheDocument();
    });
    expect(redirectSpy).not.toHaveBeenCalled();
    assertNoTechnicalJargon(container);
  });
});
