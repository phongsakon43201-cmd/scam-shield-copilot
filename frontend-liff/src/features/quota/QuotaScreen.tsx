import { useCallback, useEffect, useState } from "react";
import {
  createBillingCheckout,
  getGuardianQuota,
  type GuardianQuotaSummary,
} from "../../api/client";
import { quotaNavigation } from "./navigation";

export { quotaNavigation };

export interface QuotaScreenProps {
  onOpenVoiceSettings?: () => void;
}

type CheckoutReturnState = "success" | "cancel" | null;

const DEFAULT_LIMIT_MINUTES = 25;

function readCheckoutReturnState(): CheckoutReturnState {
  const param = new URLSearchParams(window.location.search).get("checkout");
  if (param === "success" || param === "cancel") {
    return param;
  }
  return null;
}

function isPlusPlanTier(planTier?: string): boolean {
  return typeof planTier === "string" && planTier.toLowerCase().includes("plus");
}

export function QuotaScreen({ onOpenVoiceSettings }: QuotaScreenProps) {
  const [checkoutReturn] = useState<CheckoutReturnState>(() =>
    readCheckoutReturnState(),
  );
  const [quota, setQuota] = useState<GuardianQuotaSummary | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [isCheckingOut, setIsCheckingOut] = useState<boolean>(false);
  const [checkoutError, setCheckoutError] = useState<string | null>(null);

  const fetchQuota = useCallback(async () => {
    setIsLoading(true);
    setLoadError(null);
    try {
      const data = await getGuardianQuota();
      setQuota(data);
    } catch {
      setLoadError("ไม่สามารถโหลดข้อมูลโควตาได้ในขณะนี้ กรุณาลองใหม่อีกครั้ง");
    } finally {
      setIsLoading(false);
    }
  }, []);

  useEffect(() => {
    let active = true;

    const load = async () => {
      setIsLoading(true);
      setLoadError(null);
      try {
        const data = await getGuardianQuota();
        if (active) {
          setQuota(data);
        }
      } catch {
        if (active) {
          setLoadError("ไม่สามารถโหลดข้อมูลโควตาได้ในขณะนี้ กรุณาลองใหม่อีกครั้ง");
        }
      } finally {
        if (active) {
          setIsLoading(false);
        }
      }
    };

    void load();

    return () => {
      active = false;
    };
  }, [checkoutReturn]);

  const handleUpgradeClick = async () => {
    setIsCheckingOut(true);
    setCheckoutError(null);
    try {
      const result = await createBillingCheckout({ plan: "plus_60" });
      if (!result?.checkout_url) {
        throw new Error("Missing checkout URL");
      }
      quotaNavigation.redirectTo(result.checkout_url);
    } catch {
      setCheckoutError(
        "ไม่สามารถเปิดหน้าชำระเงินได้ในขณะนี้ กรุณาลองใหม่อีกครั้ง",
      );
    } finally {
      setIsCheckingOut(false);
    }
  };

  const limitMinutes =
    quota && quota.limit_minutes > 0 ? quota.limit_minutes : DEFAULT_LIMIT_MINUTES;
  const usedMinutes = quota ? Math.max(0, quota.used_minutes) : 0;
  const rawPercent = quota
    ? Number.isFinite(quota.percent_used)
      ? Math.round(quota.percent_used)
      : Math.round((usedMinutes / limitMinutes) * 100)
    : 0;
  const percent = Math.max(0, rawPercent);
  const clampedPercent = Math.min(100, percent);
  const remainingMinutes = Math.max(0, limitMinutes - usedMinutes);

  const isExhausted = percent >= 100;
  const isWarning = !isExhausted && percent >= 80;
  const showGraceExplainer = Boolean(
    quota && (isExhausted || (isWarning && quota.in_grace_eligible)),
  );
  const isPlus = isPlusPlanTier(quota?.plan_tier);

  const barFillClass = isExhausted
    ? "bar-fill danger"
    : isWarning
      ? "bar-fill warn"
      : "bar-fill";

  let statusMessage = `ใช้งานได้ตามปกติ ยังมีเวลาคุ้มครองเหลืออีก ${remainingMinutes} นาทีในเดือนนี้`;
  if (isWarning) {
    statusMessage =
      "ใช้โควตาเกิน 80% แล้ว แนะนำอัปเกรดเป็นแพ็กเกจ Plus 60 นาที เพื่อความคุ้มครองต่อเนื่อง";
  } else if (isExhausted) {
    statusMessage = `ใช้โควตาครบ ${limitMinutes} นาทีแล้วในเดือนนี้`;
  }

  return (
    <div
      style={{ display: "flex", flexDirection: "column", gap: "14px" }}
      aria-label="หน้าโควตาและการอัปเกรด"
    >
      {checkoutReturn === "success" && (
        <div className="alert-banner calm" role="status">
          <p style={{ fontWeight: 700 }}>
            ชำระเงินเรียบร้อยแล้ว ระบบกำลังอัปเดตโควตาของคุณ
          </p>
        </div>
      )}

      {checkoutReturn === "cancel" && (
        <div className="alert-banner medium" role="status">
          <p style={{ fontWeight: 700 }}>
            ยกเลิกการชำระเงิน โควตาเดิมของคุณยังใช้งานได้ตามปกติ คุณสามารถลองใหม่ได้ทุกเมื่อ
          </p>
        </div>
      )}

      <section aria-label="เสียงเตือนและโควตาการดูแล" className="card">
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: "8px",
            flexWrap: "wrap",
          }}
        >
          <h2>เสียงเตือนและโควตาการดูแลรายเดือน</h2>
          <span
            className={
              isExhausted
                ? "status-chip danger"
                : isWarning
                  ? "status-chip warn"
                  : "status-chip"
            }
          >
            {isPlus ? "แพ็กเกจ Plus" : "แพ็กเกจฟรี"}
          </span>
        </div>

        {isLoading && !quota ? (
          <p>กำลังตรวจสอบโควตาการดูแลของคุณ...</p>
        ) : loadError && !quota ? (
          <div style={{ display: "flex", flexDirection: "column", gap: "10px" }}>
            <p role="alert">{loadError}</p>
            <button
              type="button"
              className="btn btn-outline"
              onClick={() => void fetchQuota()}
            >
              ลองโหลดใหม่
            </button>
          </div>
        ) : (
          <>
            <div
              style={{
                fontSize: "26px",
                fontWeight: 800,
                color: isExhausted
                  ? "var(--danger)"
                  : isWarning
                    ? "var(--warn)"
                    : "var(--primary)",
              }}
            >
              {usedMinutes} / {limitMinutes} นาที
            </div>

            <div
              className="bar-track"
              role="progressbar"
              aria-label="สัดส่วนการใช้งานโควตารายเดือน"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={clampedPercent}
            >
              <div
                className={barFillClass}
                style={{ width: `${clampedPercent}%` }}
              />
            </div>

            <p style={{ fontWeight: 700, color: "var(--ink)" }}>{statusMessage}</p>

            {showGraceExplainer && (
              <div
                style={{
                  backgroundColor: "var(--danger-bg)",
                  border: "2px solid var(--danger-border)",
                  borderRadius: "var(--radius-md)",
                  padding: "12px 14px",
                  display: "flex",
                  flexDirection: "column",
                  gap: "6px",
                }}
              >
                <strong style={{ color: "var(--danger)", fontSize: "16px" }}>
                  +5 นาทีคุ้มครองต่อเนื่องจนจบสาย
                </strong>
                <p style={{ color: "var(--ink)", fontSize: "15px" }}>
                  หากยังคุยสายค้างอยู่ ระบบยังคุ้มครองต่อให้ฟรีอีก +5 นาทีจนจบสาย
                  ไม่ตัดสายกลางคัน
                </p>
              </div>
            )}
          </>
        )}
      </section>

      <section
        aria-label="แพ็กเกจ Plus"
        className="card"
        style={{
          backgroundColor: "var(--primary-soft)",
          borderColor: "var(--primary-border)",
        }}
      >
        <h3
          style={{
            margin: 0,
            fontSize: "18px",
            fontWeight: 800,
            color: "var(--ink)",
          }}
        >
          แพ็กเกจ Plus (60 นาที/เดือน)
        </h3>
        {isPlus ? (
          <p style={{ color: "var(--ink)", fontWeight: 700 }}>
            คุณกำลังใช้งานแพ็กเกจ Plus 60 นาทีต่อเดือนแล้ว
          </p>
        ) : (
          <>
            <p style={{ color: "var(--ink-muted)" }}>
              คุ้มครองสายสำคัญต่อเนื่อง ไม่สะดุดกลางเดือน ชำระปลอดภัยผ่าน Stripe
            </p>
            {checkoutError && (
              <p
                role="alert"
                style={{
                  color: "var(--danger)",
                  fontWeight: 700,
                  backgroundColor: "var(--danger-bg)",
                  border: "1px solid var(--danger-border)",
                  borderRadius: "var(--radius-sm)",
                  padding: "10px 12px",
                }}
              >
                {checkoutError}
              </p>
            )}
            <button
              type="button"
              className="btn btn-primary"
              disabled={isCheckingOut}
              onClick={() => void handleUpgradeClick()}
            >
              {isCheckingOut
                ? "กำลังเปิดหน้าชำระเงิน..."
                : "อัปเกรดเป็น Plus 60 นาที"}
            </button>
          </>
        )}
      </section>

      {onOpenVoiceSettings && (
        <button
          type="button"
          className="btn btn-outline"
          onClick={onOpenVoiceSettings}
        >
          จัดการเสียงเตือนของฉัน
        </button>
      )}
    </div>
  );
}
