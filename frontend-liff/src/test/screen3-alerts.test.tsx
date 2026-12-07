import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import sseEventContract from "../../../docs/contracts/sse-events.json";
import { LiveAlertsScreen } from "../features/alerts/LiveAlertsScreen";

const FORBIDDEN_JARGON = ["SSE", "SQS", "E.164", "JWT", "Redis", "MongoDB"];

function assertNoTechnicalJargon(container: HTMLElement) {
  const text = container.textContent ?? "";
  for (const term of FORBIDDEN_JARGON) {
    expect(text).not.toContain(term);
  }
}

class MockEventSource {
  static instances: MockEventSource[] = [];

  readonly url: string;
  readonly withCredentials: boolean;
  readyState = 0;
  onopen: ((event: Event) => void) | null = null;
  onmessage: ((event: MessageEvent<string>) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;
  close = vi.fn(() => {
    this.readyState = 2;
  });

  private listeners = new Map<string, Set<(event: Event) => void>>();

  constructor(url: string | URL, init?: EventSourceInit) {
    this.url = String(url);
    this.withCredentials = Boolean(init?.withCredentials);
    MockEventSource.instances.push(this);
  }

  addEventListener(type: string, listener: (event: Event) => void): void {
    const existing = this.listeners.get(type) ?? new Set();
    existing.add(listener);
    this.listeners.set(type, existing);
  }

  removeEventListener(type: string, listener: (event: Event) => void): void {
    this.listeners.get(type)?.delete(listener);
  }

  emitOpen(): void {
    this.readyState = 1;
    const event = new Event("open");
    this.onopen?.(event);
    this.listeners.get("open")?.forEach((fn) => fn(event));
  }

  emitError(): void {
    this.readyState = 0;
    const event = new Event("error");
    this.onerror?.(event);
    this.listeners.get("error")?.forEach((fn) => fn(event));
  }

  emitMessage(payload: unknown): void {
    const data = typeof payload === "string" ? payload : JSON.stringify(payload);
    const event = new MessageEvent<string>("message", { data });
    this.onmessage?.(event);
    this.listeners.get("message")?.forEach((fn) => fn(event));
  }

  emitNamedEvent(eventName: string, payload: unknown): void {
    const data = typeof payload === "string" ? payload : JSON.stringify(payload);
    const event = new MessageEvent<string>(eventName, { data });
    this.listeners.get(eventName)?.forEach((fn) => fn(event));
  }
}

describe("Screen 3: LiveAlertsScreen (Layout B Sticky Dock)", () => {
  const originalEventSource = globalThis.EventSource;

  beforeEach(() => {
    MockEventSource.instances = [];
    Object.defineProperty(globalThis, "EventSource", {
      configurable: true,
      writable: true,
      value: MockEventSource,
    });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    Object.defineProperty(globalThis, "EventSource", {
      configurable: true,
      writable: true,
      value: originalEventSource,
    });
  });

  it("connects with { withCredentials: true }, shows calm Thai connection status, and closes on unmount", () => {
    const { container, unmount } = render(
      <LiveAlertsScreen seniorPhone="+66898881122" seniorName="คุณแม่" />,
    );

    expect(MockEventSource.instances).toHaveLength(1);
    const es = MockEventSource.instances[0];
    expect(es.url).toBe("http://localhost:8080/v1/guardian/alerts/stream");
    expect(es.withCredentials).toBe(true);

    act(() => {
      es.emitOpen();
    });
    expect(screen.getByText("เชื่อมต่อเรียลไทม์แล้ว")).toBeInTheDocument();
    assertNoTechnicalJargon(container);

    act(() => {
      es.emitError();
    });
    expect(screen.getByText("กำลังเชื่อมต่อใหม่...")).toBeInTheDocument();
    assertNoTechnicalJargon(container);

    act(() => {
      es.emitOpen();
    });
    expect(screen.getByText("เชื่อมต่อเรียลไทม์แล้ว")).toBeInTheDocument();

    unmount();
    expect(es.close).toHaveBeenCalledTimes(1);
  });

  it("transitions LOW -> MEDIUM -> HIGH/CRITICAL and ticks down the 30-second voice-injection cooldown", () => {
    vi.useFakeTimers();

    const { container } = render(
      <LiveAlertsScreen seniorPhone="0898881122" seniorName="คุณแม่" />,
    );
    const es = MockEventSource.instances[0];

    act(() => {
      es.emitOpen();
    });

    // Initial LOW calm state
    expect(screen.getByRole("heading", { name: /สายนี้ปกติ ปลอดภัย/ })).toBeInTheDocument();
    expect(container.querySelector(".alert-banner.calm")).toBeInTheDocument();

    // Incoming LOW event
    act(() => {
      es.emitMessage({
        call_id: "call-101",
        risk_tier: "LOW",
        risk_score: 0.12,
        masked_utterance: "สวัสดีครับ โทรจากฝ่ายบริการลูกค้า",
        timestamp: "2026-12-07T03:14:00Z",
      });
    });
    expect(screen.getByRole("heading", { name: /สายนี้ปกติ ปลอดภัย/ })).toBeInTheDocument();
    expect(screen.getByText(/สวัสดีครับ โทรจากฝ่ายบริการลูกค้า/)).toBeInTheDocument();
    assertNoTechnicalJargon(container);

    // Transition to MEDIUM (amber watch banner, no audio injection)
    act(() => {
      es.emitMessage({
        call_id: "call-101",
        risk_tier: "MEDIUM",
        risk_score: 0.56,
        masked_transcript: "กรุณายืนยันเลขบัญชีธนาคารเพื่อตรวจสอบสิทธิ์",
        timestamp: "2026-12-07T03:15:00Z",
      });
    });
    expect(screen.getByRole("heading", { name: /พบคำพูดน่าสงสัย \(ระดับกลาง\)/ })).toBeInTheDocument();
    expect(screen.getByText(/ยังไม่แทรกเสียงเตือนผู้สูงอายุ/)).toBeInTheDocument();
    expect(container.querySelector(".alert-banner.medium")).toBeInTheDocument();
    assertNoTechnicalJargon(container);

    // Transition to HIGH (crimson urgent banner + default 30s cooldown countdown)
    act(() => {
      es.emitMessage({
        call_id: "call-101",
        risk_tier: "HIGH",
        risk_score: 0.88,
        transcript_snippet: "บัญชีของคุณพัวพัน [บัญชีม้า] ต้องโอนเงินด่วน",
        audio_injected: true,
        timestamp: "2026-12-07T03:16:00Z",
      });
    });

    const urgentBanner = screen.getByRole("alert");
    expect(urgentBanner).toHaveClass("alert-banner");
    expect(urgentBanner).not.toHaveClass("calm");
    expect(urgentBanner).not.toHaveClass("medium");
    expect(screen.getByRole("heading", { name: /เตือนภัยด่วน: เสี่ยงมิจฉาชีพสูงมาก!/ })).toBeInTheDocument();
    expect(screen.getByText(/เว้นช่วงเตือนซ้ำอีก 30 วินาที/)).toBeInTheDocument();
    assertNoTechnicalJargon(container);

    // Tick 5 seconds -> 25 seconds remaining
    act(() => {
      vi.advanceTimersByTime(5000);
    });
    expect(screen.getByText(/เว้นช่วงเตือนซ้ำอีก 25 วินาที/)).toBeInTheDocument();

    // Incoming CRITICAL event with explicit cooldown_remaining_sec = 24
    act(() => {
      es.emitNamedEvent("alert", {
        call_id: "call-101",
        risk_tier: "CRITICAL",
        risk_score: 0.97,
        masked_utterance: "ห้ามบอกลูกหลาน ให้โอนไปบัญชีปลอดภัย [ซ่อนเลขบัญชี] ทันที",
        inject_audio: true,
        cooldown_remaining_sec: 24,
        timestamp: "2026-12-07T03:16:10Z",
      });
    });
    expect(screen.getByText(/เว้นช่วงเตือนซ้ำอีก 24 วินาที/)).toBeInTheDocument();

    // Tick down to 0
    act(() => {
      vi.advanceTimersByTime(24000);
    });
    expect(screen.queryByText(/เว้นช่วงเตือนซ้ำอีก/)).not.toBeInTheDocument();
    expect(screen.getByText(/พร้อมเตือนซ้ำหากยังมีความเสี่ยง/)).toBeInTheDocument();
    assertNoTechnicalJargon(container);
  });

  it("renders PII-masked transcript timeline and ignores malformed frames", () => {
    const { container } = render(<LiveAlertsScreen seniorName="คุณพ่อ" />);
    const es = MockEventSource.instances[0];

    expect(
      screen.getByRole("heading", { name: "ข้อความถอดเสียงล่าสุด (ซ่อนข้อมูลส่วนตัวแล้ว)" }),
    ).toBeInTheDocument();

    act(() => {
      es.emitMessage("not-valid-json");
      es.emitMessage({ ping: true });
      es.emitMessage({
        call_id: "call-202",
        risk_tier: "LOW",
        risk_score: 0.1,
        masked_utterance: "สอบถามข้อมูลพัสดุตกค้างที่ [ซ่อนที่อยู่]",
        timestamp: "2026-12-07T03:20:00Z",
      });
      es.emitMessage({
        call_id: "call-202",
        risk_tier: "CRITICAL",
        risk_score: 0.95,
        masked_utterance: "โอนเงินตรวจสอบเข้าบัญชี [ซ่อนเลขบัญชี] ภายใน 5 นาที",
        timestamp: "2026-12-07T03:21:00Z",
      });
    });

    const items = container.querySelectorAll(".transcript-item");
    expect(items).toHaveLength(2);
    expect(items[0]).not.toHaveClass("high");
    expect(items[1]).toHaveClass("high");
    expect(items[0].textContent).toContain("สอบถามข้อมูลพัสดุตกค้างที่ [ซ่อนที่อยู่]");
    expect(items[1].textContent).toContain("โอนเงินตรวจสอบเข้าบัญชี [ซ่อนเลขบัญชี] ภายใน 5 นาที");
    assertNoTechnicalJargon(container);
  });

  it("renders Layout B Sticky Dock with high-contrast tel: emergency call link", () => {
    const { container, rerender } = render(
      <LiveAlertsScreen seniorPhone="089-888-1122" seniorName="คุณแม่" />,
    );

    const dock = container.querySelector(".sticky-dock");
    expect(dock).toBeInTheDocument();

    const callLink = screen.getByRole("link", { name: "โทรหาคุณแม่ทันที" });
    expect(callLink).toHaveAttribute("href", "tel:089-888-1122");
    expect(callLink).toHaveClass("btn", "btn-danger");
    expect(dock).toContainElement(callLink);

    // Default label when seniorName is omitted (compatible with shell-navigation.test.tsx)
    rerender(<LiveAlertsScreen seniorPhone="+66898881122" />);
    const defaultLink = screen.getByRole("link", { name: "โทรหาท่านทันที" });
    expect(defaultLink).toHaveAttribute("href", "tel:+66898881122");
    assertNoTechnicalJargon(container);
  });

  it("submits post-call feedback (real scam and false alarm) to POST /v1/guardian/calls/{call_id}/feedback", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(
        JSON.stringify({
          call_id: "call-901",
          ended_by_senior_hangup: true,
          reported_false_positive: false,
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    );

    const { container } = render(<LiveAlertsScreen seniorPhone="+66898881122" seniorName="คุณแม่" />);
    const es = MockEventSource.instances[0];

    act(() => {
      es.emitMessage({
        call_id: "call-901",
        risk_tier: "HIGH",
        risk_score: 0.91,
        masked_utterance: "ให้โอนเงินด่วนเพื่อยืนยันความบริสุทธิ์",
      });
    });

    fireEvent.click(screen.getByRole("button", { name: "มิจฉาชีพจริง" }));

    await waitFor(() => {
      expect(screen.getByText(/บันทึกผลเรียบร้อยแล้ว/)).toBeInTheDocument();
    });

    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/v1/guardian/calls/call-901/feedback",
      expect.objectContaining({
        method: "POST",
        credentials: "include",
        body: JSON.stringify({
          ended_by_senior_hangup: true,
          false_positive: false,
        }),
      }),
    );
    assertNoTechnicalJargon(container);

    // New call arrives -> resets feedback state and allows marking false alarm
    fetchMock.mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          call_id: "call-902",
          ended_by_senior_hangup: false,
          reported_false_positive: true,
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    );

    act(() => {
      es.emitMessage({
        call_id: "call-902",
        risk_tier: "MEDIUM",
        risk_score: 0.52,
        masked_utterance: "โทรจากโรงพยาบาลนัดตรวจสุขภาพประจำปี",
      });
    });

    fireEvent.click(screen.getByRole("button", { name: "สายปกติ ไม่ใช่มิจฉาชีพ" }));

    await waitFor(() => {
      expect(screen.getByText(/บันทึกผลเรียบร้อยแล้ว/)).toBeInTheDocument();
    });

    expect(fetchMock).toHaveBeenLastCalledWith(
      "http://localhost:8080/v1/guardian/calls/call-902/feedback",
      expect.objectContaining({
        method: "POST",
        credentials: "include",
        body: JSON.stringify({
          ended_by_senior_hangup: false,
          false_positive: true,
        }),
      }),
    );
    assertNoTechnicalJargon(container);
  });

  it("handles named backend SSE events (MEDIUM_RISK_WARNING, HIGH_RISK_CRITICAL, CRITICAL_RISK_ALERT) and arms 30s cooldown when inject_audio=true with cooldown_remaining_sec=0", () => {
    vi.useFakeTimers();

    const { container, unmount } = render(
      <LiveAlertsScreen seniorPhone="+66898881122" seniorName="คุณแม่" />,
    );
    const es = MockEventSource.instances[0];
    const removeSpy = vi.spyOn(es, "removeEventListener");

    act(() => {
      es.emitOpen();
    });

    // Named event: MEDIUM_RISK_WARNING
    act(() => {
      es.emitNamedEvent("MEDIUM_RISK_WARNING", {
        event_type: "MEDIUM_RISK_WARNING",
        call_id: "call-named-1",
        risk_tier: "MEDIUM",
        risk_score: 0.62,
        masked_utterance: "ขอตรวจสอบข้อมูลบัญชีธนาคารเพิ่มเติมครับ",
        timestamp: "2026-12-07T04:01:00Z",
      });
    });

    expect(screen.getByRole("heading", { name: /พบคำพูดน่าสงสัย \(ระดับกลาง\)/ })).toBeInTheDocument();
    expect(screen.getByText(/ขอตรวจสอบข้อมูลบัญชีธนาคารเพิ่มเติมครับ/)).toBeInTheDocument();

    // Named event: HIGH_RISK_CRITICAL with inject_audio: true, cooldown_remaining_sec: 0 -> must arm 30s countdown
    act(() => {
      es.emitNamedEvent("HIGH_RISK_CRITICAL", {
        event_type: "HIGH_RISK_CRITICAL",
        call_id: "call-named-1",
        risk_tier: "HIGH",
        risk_score: 0.91,
        masked_utterance: "ต้องโอนเงินเข้าบัญชีกลางภายใน 10 นาที",
        inject_audio: true,
        cooldown_remaining_sec: 0,
        timestamp: "2026-12-07T04:02:00Z",
      });
    });

    expect(screen.getByRole("alert")).toBeInTheDocument();
    expect(screen.getByText(/ต้องโอนเงินเข้าบัญชีกลางภายใน 10 นาที/)).toBeInTheDocument();
    expect(screen.getByText(/เว้นช่วงเตือนซ้ำอีก 30 วินาที/)).toBeInTheDocument();

    act(() => {
      vi.advanceTimersByTime(3000);
    });
    expect(screen.getByText(/เว้นช่วงเตือนซ้ำอีก 27 วินาที/)).toBeInTheDocument();

    // Named event: CRITICAL_RISK_ALERT with inject_audio: true, cooldown_remaining_sec: 0 -> re-arms 30s countdown
    act(() => {
      es.emitNamedEvent("CRITICAL_RISK_ALERT", {
        event_type: "CRITICAL_RISK_ALERT",
        call_id: "call-named-1",
        risk_tier: "CRITICAL",
        risk_score: 0.98,
        masked_utterance: "ห้ามบอกลูกหลาน รีบโอนเงินไปที่ [ซ่อนเลขบัญชี] ทันที",
        inject_audio: true,
        cooldown_remaining_sec: 0,
        timestamp: "2026-12-07T04:03:00Z",
      });
    });

    expect(screen.getByText(/ห้ามบอกลูกหลาน รีบโอนเงินไปที่ \[ซ่อนเลขบัญชี\] ทันที/)).toBeInTheDocument();
    expect(screen.getByText(/เว้นช่วงเตือนซ้ำอีก 30 วินาที/)).toBeInTheDocument();
    assertNoTechnicalJargon(container);

    unmount();
    expect(removeSpy).toHaveBeenCalledWith("MEDIUM_RISK_WARNING", expect.any(Function));
    expect(removeSpy).toHaveBeenCalledWith("HIGH_RISK_CRITICAL", expect.any(Function));
    expect(removeSpy).toHaveBeenCalledWith("CRITICAL_RISK_ALERT", expect.any(Function));
  });

  it("populates sticky dock tel: link from listSeniorPhones() when seniorPhone prop is not provided", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          guardian_id: "g-1",
          count: 1,
          max_phones: 2,
          phones: [
            {
              id: "pb-1",
              guardian_id: "g-1",
              phone_e164: "+66898881122",
              senior_name: "คุณยายสมศรี",
            },
          ],
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    );

    const { container } = render(<LiveAlertsScreen />);

    await waitFor(() => {
      const link = screen.getByRole("link", { name: "โทรหาคุณยายสมศรีทันที" });
      expect(link).toHaveAttribute("href", "tel:+66898881122");
    });

    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/v1/guardian/seniors/phones",
      expect.objectContaining({
        method: "GET",
        credentials: "include",
      }),
    );
    assertNoTechnicalJargon(container);
  });

  it("subscribes to every canonical SSE event name defined in docs/contracts/sse-events.json", () => {
    const addSpy = vi.spyOn(MockEventSource.prototype, "addEventListener");
    const removeSpy = vi.spyOn(MockEventSource.prototype, "removeEventListener");

    const { unmount } = render(
      <LiveAlertsScreen seniorPhone="+66898881122" seniorName="คุณแม่" />,
    );

    expect(sseEventContract.events.length).toBeGreaterThan(0);

    const subscribedEvents = new Set(addSpy.mock.calls.map(([eventName]) => eventName));
    for (const contractEvent of sseEventContract.events) {
      expect(subscribedEvents.has(contractEvent)).toBe(true);
    }

    unmount();

    const unsubscribedEvents = new Set(removeSpy.mock.calls.map(([eventName]) => eventName));
    for (const contractEvent of sseEventContract.events) {
      expect(unsubscribedEvents.has(contractEvent)).toBe(true);
    }
  });
});
