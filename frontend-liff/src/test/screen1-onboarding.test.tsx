import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { clearAuthToken, getAuthToken } from "../api/client";
import { OnboardingScreen } from "../features/onboarding/OnboardingScreen";

const FORBIDDEN_JARGON = [
  "SSE",
  "SQS",
  "E.164",
  "JWT",
  "Redis",
  "MongoDB",
  "PDPA Section 26",
  "PDPA",
];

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

describe("Screen 1: OnboardingScreen (OTP & VoiceProfile)", () => {
  beforeEach(() => {
    clearAuthToken();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("handles OTP request, 60-second resend cooldown countdown, and OTP verification", async () => {
    vi.useFakeTimers();

    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({
          status: "sent",
          phone_e164: "+66812345678",
          expires_in_sec: 300,
          cooldown_sec: 60,
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          token: "test-session-token",
          guardian: {
            id: "guardian-1",
            phone_e164: "+66812345678",
          },
        }),
      );

    const { container } = render(<OnboardingScreen isSetupMode />);

    const phoneInput = screen.getByLabelText(/เบอร์มือถือของคุณ/);
    fireEvent.change(phoneInput, { target: { value: "0812345678" } });

    const requestBtn = screen.getByRole("button", { name: /ขอรหัส OTP ทาง SMS/ });
    await act(async () => {
      fireEvent.click(requestBtn);
    });

    expect(fetchMock).toHaveBeenNthCalledWith(
      1,
      "http://localhost:8080/v1/auth/otp/request",
      expect.objectContaining({
        method: "POST",
        credentials: "include",
        body: JSON.stringify({ phone: "0812345678" }),
      }),
    );

    const cooldownBtn = screen.getByRole("button", {
      name: /ขอรหัสใหม่ได้ใน 60 วินาที/,
    });
    expect(cooldownBtn).toBeDisabled();

    act(() => {
      vi.advanceTimersByTime(5000);
    });
    expect(
      screen.getByRole("button", { name: /ขอรหัสใหม่ได้ใน 55 วินาที/ }),
    ).toBeDisabled();

    const otpInput = screen.getByLabelText(/รหัส OTP 6 หลัก/);
    fireEvent.change(otpInput, { target: { value: "123456" } });

    const verifyBtn = screen.getByRole("button", { name: /ยืนยันรหัส OTP/ });
    await act(async () => {
      fireEvent.click(verifyBtn);
    });

    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      "http://localhost:8080/v1/auth/otp/verify",
      expect.objectContaining({
        method: "POST",
        credentials: "include",
        body: JSON.stringify({ phone: "0812345678", otp: "123456" }),
      }),
    );

    expect(screen.getByText(/ยืนยันตัวตนสำเร็จแล้ว/)).toBeInTheDocument();
    expect(getAuthToken()).toBe("test-session-token");

    act(() => {
      vi.advanceTimersByTime(55000);
    });
    expect(
      screen.getByRole("button", { name: /ขอรหัส OTP ทาง SMS/ }),
    ).toBeEnabled();

    assertNoTechnicalJargon(container);
  });

  it("shows calm plain-Thai error messages for cooldown (429), expired (401), and max attempts (429)", async () => {
    const user = userEvent.setup();

    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse(
          {
            error_code: "otp_cooldown",
            message: "Too many OTP requests in cooldown",
            retry_after_sec: 45,
          },
          429,
        ),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            error_code: "otp_expired",
            message: "OTP expired",
          },
          401,
        ),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            error_code: "otp_max_attempts",
            message: "Max verification attempts exceeded",
          },
          429,
        ),
      );

    const { container } = render(<OnboardingScreen isSetupMode />);

    await user.type(screen.getByLabelText(/เบอร์มือถือของคุณ/), "0812345678");
    await user.click(screen.getByRole("button", { name: /ขอรหัส OTP ทาง SMS/ }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      /เพิ่งขอรหัสไปแล้ว กรุณารอสักครู่/,
    );
    expect(
      screen.getByRole("button", { name: /ขอรหัสใหม่ได้ใน 45 วินาที/ }),
    ).toBeDisabled();
    assertNoTechnicalJargon(container);

    // Verify with expired OTP (401)
    await user.type(screen.getByLabelText(/รหัส OTP 6 หลัก/), "000000");
    await user.click(screen.getByRole("button", { name: /ยืนยันรหัส OTP/ }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      /รหัส OTP หมดอายุแล้ว กรุณากดขอรหัสใหม่/,
    );
    assertNoTechnicalJargon(container);

    // Verify with max attempts exceeded (429)
    await user.click(screen.getByRole("button", { name: /ยืนยันรหัส OTP/ }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      /กรอกรหัสผิดเกินจำนวนครั้งที่กำหนด/,
    );
    assertNoTechnicalJargon(container);
  });

  it("enforces explicit consent gate before enabling voice recording or upload", async () => {
    const user = userEvent.setup();
    const { container } = render(<OnboardingScreen isSetupMode />);

    const consentCheckbox = screen.getByRole("checkbox", {
      name: /ฉันยินยอมให้ระบบใช้ตัวอย่างเสียง 30 วินาที เพื่อสร้างเสียงเตือนความปลอดภัย/,
    });
    const recordBtn = screen.getByRole("button", {
      name: /เริ่มอัดเสียง 30 วินาที/,
    });
    const fileInput = screen.getByLabelText(/อัปโหลดไฟล์เสียงแทนการอัดเสียง/);

    expect(consentCheckbox).not.toBeChecked();
    expect(recordBtn).toBeDisabled();
    expect(fileInput).toBeDisabled();
    expect(
      screen.getByText(
        "ระบบลบไฟล์เสียงต้นฉบับทันทีหลังสร้างเสร็จ ไม่เก็บไฟล์เสียงดิบไว้",
      ),
    ).toBeInTheDocument();

    await user.click(consentCheckbox);

    expect(consentCheckbox).toBeChecked();
    expect(recordBtn).toBeEnabled();
    expect(fileInput).toBeEnabled();
    assertNoTechnicalJargon(container);
  });

  it("records via MediaRecorder, creates VoiceProfile, shows deletion assurance, and calls onCompleted in setup mode", async () => {
    const user = userEvent.setup();
    const onCompleted = vi.fn();

    const stopTrackMock = vi.fn();
    const mockStream = {
      getTracks: () => [{ stop: stopTrackMock }],
    } as unknown as MediaStream;

    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: vi.fn().mockResolvedValue(mockStream),
      },
    });

    class MockMediaRecorder {
      state: "inactive" | "recording" = "inactive";
      ondataavailable: ((event: { data: Blob }) => void) | null = null;
      onstop: (() => void) | null = null;

      start() {
        this.state = "recording";
      }

      stop() {
        this.state = "inactive";
        const audioBlob = new Blob(["fake-thai-voice-sample"], {
          type: "audio/webm",
        });
        this.ondataavailable?.({ data: audioBlob });
        this.onstop?.();
      }
    }

    vi.stubGlobal("MediaRecorder", MockMediaRecorder);

    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse(
        {
          id: "vp-1",
          guardian_id: "guardian-1",
          status: "READY",
          consent_pdpa_26: true,
          warning_mp3_key: "warnings/g1.mp3",
        },
        201,
      ),
    );

    const { container } = render(
      <OnboardingScreen isSetupMode onCompleted={onCompleted} />,
    );

    await user.click(
      screen.getByRole("checkbox", {
        name: /ฉันยินยอมให้ระบบใช้ตัวอย่างเสียง 30 วินาที/,
      }),
    );

    await user.click(
      screen.getByRole("button", { name: /เริ่มอัดเสียง 30 วินาที/ }),
    );

    const stopBtn = await screen.findByRole("button", {
      name: /หยุดอัดและสร้างเสียงเตือน/,
    });
    await user.click(stopBtn);

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "http://localhost:8080/v1/guardian/voice-profile",
        expect.objectContaining({
          method: "POST",
          credentials: "include",
        }),
      );
    });

    const postCall = fetchMock.mock.calls[0];
    const parsedBody = JSON.parse(String(postCall[1]?.body));
    expect(parsedBody.consent_granted).toBe(true);
    expect(parsedBody.sample_audio_base64.length).toBeGreaterThan(0);
    expect(parsedBody.warning_text).toContain("คุณพ่อคุณแม่คะ");

    expect(
      await screen.findByText(
        /สร้างเสียงเตือนสำเร็จแล้ว.*ระบบลบไฟล์เสียงต้นฉบับทันทีหลังสร้างเสร็จ ไม่เก็บไฟล์เสียงดิบไว้/,
      ),
    ).toBeInTheDocument();
    expect(stopTrackMock).toHaveBeenCalled();
    expect(onCompleted).toHaveBeenCalledTimes(1);
    assertNoTechnicalJargon(container);
  });

  it("supports fallback audio file upload to create VoiceProfile", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse(
        {
          id: "vp-2",
          guardian_id: "guardian-1",
          status: "READY",
          consent_pdpa_26: true,
        },
        201,
      ),
    );

    const { container } = render(<OnboardingScreen isSetupMode={false} />);

    await user.click(
      screen.getByRole("checkbox", {
        name: /ฉันยินยอมให้ระบบใช้ตัวอย่างเสียง 30 วินาที/,
      }),
    );

    const fileInput = screen.getByLabelText(
      /อัปโหลดไฟล์เสียงแทนการอัดเสียง/,
    ) as HTMLInputElement;
    const audioFile = new File(["mock-mp3-bytes"], "voice-sample.mp3", {
      type: "audio/mpeg",
    });

    fireEvent.change(fileInput, { target: { files: [audioFile] } });

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "http://localhost:8080/v1/guardian/voice-profile",
        expect.objectContaining({
          method: "POST",
        }),
      );
    });

    const parsedBody = JSON.parse(String(fetchMock.mock.calls[0][1]?.body));
    expect(parsedBody.consent_granted).toBe(true);
    expect(parsedBody.sample_audio_base64.length).toBeGreaterThan(0);
    expect(await screen.findByText(/สร้างเสียงเตือนสำเร็จแล้ว/)).toBeInTheDocument();
    assertNoTechnicalJargon(container);
  });

  it("requires explicit confirmation dialog before calling DELETE /v1/guardian/voice-profile", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({
        guardian_id: "guardian-1",
        status: "ERASED",
      }),
    );

    const { container } = render(<OnboardingScreen isSetupMode={false} />);

    // Open confirmation dialog
    await user.click(
      screen.getByRole("button", { name: /ลบโปรไฟล์เสียงถาวร/ }),
    );

    const dialog = screen.getByRole("alertdialog");
    expect(dialog).toBeInTheDocument();
    expect(dialog).toHaveTextContent(/ยืนยันการลบโปรไฟล์เสียงถาวร/);
    expect(fetchMock).not.toHaveBeenCalled();

    // Cancel does not call DELETE
    await user.click(screen.getByRole("button", { name: /ยกเลิก/ }));
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();

    // Open again and confirm permanent erase
    await user.click(
      screen.getByRole("button", { name: /ลบโปรไฟล์เสียงถาวร/ }),
    );
    await user.click(screen.getByRole("button", { name: /ยืนยันลบถาวร/ }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "http://localhost:8080/v1/guardian/voice-profile",
        expect.objectContaining({
          method: "DELETE",
          credentials: "include",
        }),
      );
    });

    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(
      await screen.findByText(/ลบโปรไฟล์เสียงถาวรเรียบร้อยแล้ว/),
    ).toBeInTheDocument();
    assertNoTechnicalJargon(container);
  });

  it("closes permanent erase dialog on Escape key and maps 422/502 voice errors to calm Thai messages", async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({ error_code: "PDPA_26_CONSENT_REQUIRED", message: "consent required" }, 422),
      )
      .mockResolvedValueOnce(
        jsonResponse({ error_code: "VOICE_SYNTHESIS_FAILED", message: "tts failed" }, 502),
      );

    const { container } = render(<OnboardingScreen isSetupMode={false} />);

    // Open erase dialog and press Escape -> closes
    await user.click(screen.getByRole("button", { name: /ลบโปรไฟล์เสียงถาวร/ }));
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
    fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();

    // Grant consent and upload file -> 422 mapped to calm Thai message without jargon
    await user.click(
      screen.getByRole("checkbox", {
        name: /ฉันยินยอมให้ระบบใช้ตัวอย่างเสียง 30 วินาที/,
      }),
    );
    const fileInput = screen.getByLabelText(
      /อัปโหลดไฟล์เสียงแทนการอัดเสียง/,
    ) as HTMLInputElement;
    const audioFile = new File(["mock-mp3"], "voice.mp3", { type: "audio/mpeg" });

    fireEvent.change(fileInput, { target: { files: [audioFile] } });
    expect(await screen.findByRole("alert")).toHaveTextContent(
      /กรุณาติ๊กยินยอมการใช้เสียงก่อนสร้างเสียงเตือนความปลอดภัย/,
    );
    assertNoTechnicalJargon(container);

    // Retry -> 502 mapped to calm Thai message
    fireEvent.change(fileInput, { target: { files: [audioFile] } });
    expect(await screen.findByRole("alert")).toHaveTextContent(
      /ระบบสร้างเสียงเตือนขัดข้องชั่วคราว/,
    );
    assertNoTechnicalJargon(container);
  });
});
