import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { AdminPilotScreen } from "../features/admin/AdminPilotScreen";
import { requestOtp, verifyOtp } from "../api/client";

vi.mock("../api/client", () => ({
  getApiBaseUrl: () => "http://localhost:8080",
  getAuthToken: () => "pilot-token",
  requestOtp: vi.fn(),
  verifyOtp: vi.fn(),
}));

const summary = {
  activation_rate: 0.72,
  high_risk_hangup_rate: 0.84,
  p95_latency_ms: 2800,
  real_paid_wtp_rate: 0.4,
  total_households: 25,
  total_screened_calls: 63,
};

describe("AdminPilotScreen", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("asks for OTP after an unauthenticated response and then loads the validation gates", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(new Response("{}", { status: 401 }))
      .mockResolvedValueOnce(new Response(JSON.stringify(summary), { status: 200 }));
    vi.mocked(requestOtp).mockResolvedValue({
      status: "sent", phone_e164: "+66815551111", expires_in_sec: 300, cooldown_sec: 60,
    });
    vi.mocked(verifyOtp).mockResolvedValue({
      token: "pilot-token",
      guardian: { id: "g-1", phone_e164: "+66815551111" },
    });

    render(<AdminPilotScreen />);
    expect(await screen.findByRole("heading", { name: "เข้าสู่ระบบผู้ดูแลโครงการ" })).toBeInTheDocument();
    await user.type(screen.getByLabelText("เบอร์มือถือ"), "0815551111");
    await user.click(screen.getByRole("button", { name: "ส่งรหัส OTP" }));
    await user.type(screen.getByLabelText("รหัส OTP"), "123456");
    await user.click(screen.getByRole("button", { name: "เข้าสู่ระบบ" }));

    expect(requestOtp).toHaveBeenCalledWith({ phone: "0815551111" });
    expect(verifyOtp).toHaveBeenCalledWith({ phone: "0815551111", otp: "123456" });
    expect(await screen.findByText("72%" )).toBeInTheDocument();
    expect(fetchMock).toHaveBeenLastCalledWith(
      "http://localhost:8080/v1/validation/summary",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  it("shows a labeled local test code when the OTP response includes dev_otp", async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(new Response("{}", { status: 401 }));
    vi.mocked(requestOtp).mockResolvedValue({
      status: "sent", phone_e164: "+66815551111", expires_in_sec: 300, cooldown_sec: 60, dev_otp: "654321",
    });

    render(<AdminPilotScreen />);
    await user.type(await screen.findByRole("textbox"), "0815551111");
    await user.click(screen.getAllByRole("button")[0]);

    expect(await screen.findByText(/รหัสทดสอบสำหรับเครื่องนี้:/)).toBeInTheDocument();
    expect(await screen.findByText("654321")).toBeInTheDocument();
  });

  it("shows a friendly access denied message after a 403", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response("{}", { status: 403 }),
    );

    render(<AdminPilotScreen />);
    expect(await screen.findByText(/เบอร์นี้ยังไม่มีสิทธิ์ดูผลทดลอง/)).toBeInTheDocument();
  });

  it("shows all three pilot gates and their Go progress when authorized", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(JSON.stringify(summary), { status: 200 }),
    );

    render(<AdminPilotScreen />);
    await waitFor(() => expect(screen.getByText("72%")).toBeInTheDocument());
    expect(screen.getByText("84%" )).toBeInTheDocument();
    expect(screen.getByText(/แจ้งเตือนใน 2\.8 วินาที/)).toBeInTheDocument();
    expect(screen.getByRole("progressbar", { name: "ยอมจ่ายเงินจริง 40%" })).toBeInTheDocument();
    expect(screen.getAllByText("ผ่านเป้าหมาย")).toHaveLength(3);
  });

  it.each([
    { label: "Pivot", activation_rate: 0.72, high_risk_hangup_rate: 0.5, p95_latency_ms: 2500, real_paid_wtp_rate: 0.1 },
    { label: "Kill", activation_rate: 0.2, high_risk_hangup_rate: 0.5, p95_latency_ms: 3500, real_paid_wtp_rate: 0.1 },
  ])("shows the $label decision when the pilot gates miss thresholds", async ({ label, ...metrics }) => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ ...summary, ...metrics }), { status: 200 }),
    );

    render(<AdminPilotScreen />);
    expect(await screen.findByText(label)).toBeInTheDocument();
  });
});
