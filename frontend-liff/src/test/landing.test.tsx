import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LandingScreen } from "../features/landing/LandingScreen";

describe("Public landing page", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it("compares the scam and family voice samples", async () => {
    const user = userEvent.setup();
    render(<LandingScreen onStartSetup={vi.fn()} />);

    expect(screen.getByText(/ช่วยโอนเงินให้หนูก่อนได้ไหมคะ/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "เสียงเตือนจากครอบครัว" }));

    expect(screen.getByText(/วางสายแล้วโทรกลับหาหนูก่อนค่ะ/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "เสียงเตือนจากครอบครัว" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("button", { name: "เล่นตัวอย่างเสียง" })).toBeInTheDocument();
    expect(screen.getByText(/ลบไฟล์เสียงต้นฉบับทันที.*PDPA ม.26/)).toBeInTheDocument();
    expect(screen.getByText("ไม่บันทึกเสียงสนทนาระหว่างสาย")).toBeInTheDocument();
    expect(screen.getByText("฿149 / เดือน")).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "เริ่มทดลองฟรี 14 วัน" })).toHaveLength(2);
  });

  it("stops the preview on demand and resets after the speech timer fallback", async () => {
    vi.useFakeTimers();
    render(<LandingScreen onStartSetup={vi.fn()} />);

    fireEvent.click(screen.getByRole("button", { name: "เล่นตัวอย่างเสียง" }));
    expect(screen.getByRole("button", { name: "หยุดตัวอย่างเสียง" })).toHaveAttribute("aria-pressed", "true");
    expect(document.querySelector(".voice-sample-quote.is-speaking")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "หยุดตัวอย่างเสียง" }));
    expect(screen.getByRole("button", { name: "เล่นตัวอย่างเสียง" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "เล่นตัวอย่างเสียง" }));
    act(() => { vi.advanceTimersByTime(8000); });
    expect(screen.getByRole("button", { name: "เล่นตัวอย่างเสียง" })).toBeInTheDocument();
    vi.useRealTimers();
  });

  it("submits a valid waitlist contact to the API with its contact type and optional note", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response("{}", { status: 201, headers: { "Content-Type": "application/json" } }),
    );
    render(<LandingScreen onStartSetup={vi.fn()} />);

    await user.selectOptions(screen.getByRole("combobox", { name: "ช่องทางติดต่อ" }), "line");
    await user.type(screen.getByRole("textbox", { name: "LINE ID" }), "family.line_1");
    await user.type(screen.getByRole("textbox", { name: "ข้อความเพิ่มเติม (ไม่บังคับ)" }), "สนใจทดลองใช้");
    await user.click(screen.getByRole("button", { name: "ลงทะเบียนรอรับข่าวสาร" }));

    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/v1/waitlist",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({
          contact_type: "line",
          contact_value: "family.line_1",
          note: "สนใจทดลองใช้",
        }),
      }),
    );
    expect(await screen.findByText("ลงทะเบียนความสนใจเรียบร้อยแล้ว")).toHaveAttribute("role", "status");
  });

  it("blocks invalid Thai phone numbers before submitting the waitlist form", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.spyOn(globalThis, "fetch");
    render(<LandingScreen onStartSetup={vi.fn()} />);

    await user.selectOptions(screen.getByRole("combobox", { name: "ช่องทางติดต่อ" }), "phone");
    const phoneInput = screen.getByRole("textbox", { name: "เบอร์โทรศัพท์" });
    await user.type(phoneInput, "123");
    await user.click(screen.getByRole("button", { name: "ลงทะเบียนรอรับข่าวสาร" }));

    expect(phoneInput).toBeInvalid();
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
