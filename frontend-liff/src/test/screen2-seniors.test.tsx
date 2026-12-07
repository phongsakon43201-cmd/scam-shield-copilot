import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SeniorsScreen } from "../features/seniors/SeniorsScreen";

const FORBIDDEN_JARGON = ["SSE", "SQS", "E.164", "JWT", "Redis", "MongoDB"];

function assertNoTechnicalJargon(container: HTMLElement) {
  const text = container.textContent ?? "";
  for (const term of FORBIDDEN_JARGON) {
    expect(text).not.toContain(term);
  }
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("Screen 2: ProtectedSenior Setup & Speed-Dial #1 Guide (Layout A)", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("loads existing registered ProtectedSenior numbers on mount and displays count", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({
        guardian_id: "g-1",
        count: 1,
        max_phones: 2,
        phones: [
          {
            id: "p-1",
            guardian_id: "g-1",
            senior_name: "คุณแม่สมศรี",
            phone_e164: "+66898881122",
            label: "มือถือ",
          },
        ],
      }),
    );

    const { container } = render(<SeniorsScreen isSetupMode={false} />);

    expect(
      screen.getByRole("heading", { name: /เบอร์ผู้สูงอายุและคู่มือปุ่มโทรด่วน/ }),
    ).toBeInTheDocument();

    expect(await screen.findByText("คุณแม่สมศรี")).toBeInTheDocument();
    expect(screen.getByText("089-888-1122")).toBeInTheDocument();
    expect(screen.getByText(/1\s*\/\s*2\s*เบอร์/)).toBeInTheDocument();

    expect(fetchMock).toHaveBeenCalledWith(
      "http://localhost:8080/v1/guardian/seniors/phones",
      expect.objectContaining({
        method: "GET",
        credentials: "include",
      }),
    );
    assertNoTechnicalJargon(container);
  });

  it("registers up to 2 senior numbers and enforces the 2/2 household limit UI", async () => {
    const user = userEvent.setup();
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({
          guardian_id: "g-1",
          count: 0,
          max_phones: 2,
          phones: [],
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            id: "p-1",
            guardian_id: "g-1",
            senior_name: "คุณแม่สมศรี",
            phone_e164: "+66898881122",
            label: "มือถือ",
          },
          201,
        ),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            id: "p-2",
            guardian_id: "g-1",
            senior_name: "คุณพ่อสมชาย",
            phone_e164: "+66812345678",
            label: "มือถือ",
          },
          201,
        ),
      );

    const onCompleted = vi.fn();
    const { container } = render(
      <SeniorsScreen isSetupMode onCompleted={onCompleted} />,
    );

    await waitFor(() => {
      expect(screen.getByText(/0\s*\/\s*2\s*เบอร์/)).toBeInTheDocument();
    });

    const nameInput = screen.getByLabelText(/ชื่อผู้สูงอายุ/);
    const phoneInput = screen.getByLabelText(/เบอร์มือถือผู้สูงอายุ/);
    const submitButton = screen.getByRole("button", { name: /บันทึกเบอร์ผู้สูงอายุ/ });

    // Register 1st senior phone
    await user.type(nameInput, "คุณแม่สมศรี");
    await user.type(phoneInput, "089-888-1122");
    await user.click(submitButton);

    expect(await screen.findByText("คุณแม่สมศรี")).toBeInTheDocument();
    expect(screen.getByText("089-888-1122")).toBeInTheDocument();
    expect(screen.getByText(/1\s*\/\s*2\s*เบอร์/)).toBeInTheDocument();

    // Register 2nd senior phone
    await user.type(nameInput, "คุณพ่อสมชาย");
    await user.type(phoneInput, "0812345678");
    await user.click(submitButton);

    expect(await screen.findByText("คุณพ่อสมชาย")).toBeInTheDocument();
    expect(screen.getByText("081-234-5678")).toBeInTheDocument();
    expect(screen.getByText(/2\s*\/\s*2\s*เบอร์/)).toBeInTheDocument();

    // 2/2 limit reached: calm Thai message & disabled add form
    expect(screen.getByText(/ครบจำนวนสูงสุด 2 เบอร์ต่อครอบครัวแล้ว/)).toBeInTheDocument();
    expect(nameInput).toBeDisabled();
    expect(phoneInput).toBeDisabled();
    expect(submitButton).toBeDisabled();

    // Verify POST calls
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      "http://localhost:8080/v1/guardian/seniors/phones",
      expect.objectContaining({
        method: "POST",
        credentials: "include",
        body: JSON.stringify({
          senior_name: "คุณแม่สมศรี",
          phone_number: "089-888-1122",
        }),
      }),
    );

    // Finish setup button calls onCompleted
    await user.click(screen.getByRole("button", { name: /เริ่มใช้งานหน้าเฝ้าระวัง/ }));
    expect(onCompleted).toHaveBeenCalledTimes(1);

    assertNoTechnicalJargon(container);
  });

  it("shows friendly Thai validation error for invalid phone format and conflict error without jargon", async () => {
    const user = userEvent.setup();
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({
          guardian_id: "g-1",
          count: 0,
          max_phones: 2,
          phones: [],
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            code: "PHONE_ALREADY_BOUND",
            error: "phone number +66898881122 is already bound in E.164 registry",
          },
          409,
        ),
      );

    const { container } = render(<SeniorsScreen isSetupMode={false} />);

    await waitFor(() => {
      expect(screen.getByText(/0\s*\/\s*2\s*เบอร์/)).toBeInTheDocument();
    });

    const nameInput = screen.getByLabelText(/ชื่อผู้สูงอายุ/);
    const phoneInput = screen.getByLabelText(/เบอร์มือถือผู้สูงอายุ/);
    const submitButton = screen.getByRole("button", { name: /บันทึกเบอร์ผู้สูงอายุ/ });

    // Invalid phone number (client-side friendly validation)
    await user.type(nameInput, "คุณแม่");
    await user.type(phoneInput, "12345");
    await user.click(submitButton);

    expect(
      screen.getByRole("alert"),
    ).toHaveTextContent(/กรุณากรอกเบอร์โทรศัพท์ไทยให้ถูกต้อง/);
    // Should NOT have triggered POST
    expect(fetchMock).toHaveBeenCalledTimes(1);
    assertNoTechnicalJargon(container);

    // Valid phone format that triggers 409 PHONE_ALREADY_BOUND from server
    await user.clear(phoneInput);
    await user.type(phoneInput, "0898881122");
    await user.click(submitButton);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      /เบอร์นี้ถูกลงทะเบียนไว้กับครอบครัวอื่นแล้ว/,
    );
    expect(fetchMock).toHaveBeenCalledTimes(2);
    assertNoTechnicalJargon(container);
  });

  it("renders high-contrast Senior Speed-Dial #1 guide classes and keypad #1 highlight", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({
        guardian_id: "g-1",
        count: 0,
        max_phones: 2,
        phones: [],
      }),
    );

    const { container } = render(<SeniorsScreen isSetupMode />);

    await waitFor(() => {
      expect(screen.getByText(/0\s*\/\s*2\s*เบอร์/)).toBeInTheDocument();
    });

    const guide = container.querySelector(".senior-guide");
    const guideTitle = container.querySelector(".senior-guide-title");
    const guideSteps = container.querySelectorAll(".senior-guide-step");
    const keypadGrid = container.querySelector(".keypad-grid");
    const highlightedKey = container.querySelector(".keypad-key.highlight");

    expect(guide).not.toBeNull();
    expect(guideTitle).not.toBeNull();
    expect(guideSteps.length).toBeGreaterThanOrEqual(3);
    expect(keypadGrid).not.toBeNull();
    expect(highlightedKey).not.toBeNull();
    expect(highlightedKey?.textContent).toContain("1");
    expect(highlightedKey?.textContent).toContain("กดค้าง");

    assertNoTechnicalJargon(container);
  });

  it("copies plain-Thai Speed-Dial #1 instructions via clipboard and handles fallback gracefully", async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({
        guardian_id: "g-1",
        count: 1,
        max_phones: 2,
        phones: [
          {
            id: "p-1",
            guardian_id: "g-1",
            senior_name: "คุณแม่สมศรี",
            phone_e164: "+66898881122",
            label: "มือถือ",
          },
        ],
      }),
    );

    const writeTextMock = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: writeTextMock },
      configurable: true,
    });

    const { container } = render(<SeniorsScreen isSetupMode={false} />);

    expect(await screen.findByText("คุณแม่สมศรี")).toBeInTheDocument();

    const copyButton = screen.getByRole("button", { name: /คัดลอกคู่มือส่งให้ท่าน/ });
    await user.click(copyButton);

    expect(writeTextMock).toHaveBeenCalledTimes(1);
    const copiedText = writeTextMock.mock.calls[0][0] as string;
    expect(copiedText).toContain("ปุ่มโทรด่วนเลข 1");
    expect(copiedText).toContain("กดค้างที่เลข 1");
    for (const term of FORBIDDEN_JARGON) {
      expect(copiedText).not.toContain(term);
    }

    expect(await screen.findByRole("status")).toHaveTextContent(/คัดลอกคู่มือแล้ว/);

    // Test graceful fallback when clipboard rejects
    writeTextMock.mockRejectedValueOnce(new Error("Clipboard permission denied"));
    await user.click(copyButton);

    expect(await screen.findByRole("status")).toBeInTheDocument();
    assertNoTechnicalJargon(container);
  });
});
