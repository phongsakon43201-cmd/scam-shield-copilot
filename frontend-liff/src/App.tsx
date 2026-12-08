import { useEffect, useState } from "react";
import { LiveAlertsScreen } from "./features/alerts/LiveAlertsScreen";
import { AdminPilotScreen } from "./features/admin/AdminPilotScreen";
import { LandingScreen } from "./features/landing/LandingScreen";
import { OnboardingScreen } from "./features/onboarding/OnboardingScreen";
import { QuotaScreen } from "./features/quota/QuotaScreen";
import { SeniorsScreen } from "./features/seniors/SeniorsScreen";

export type HomeTab = "alerts" | "seniors" | "quota";
export type SetupStep = 1 | 2;

export const SETUP_COMPLETE_STORAGE_KEY = "scam_shield_setup_complete";

interface InitialRoute {
  mode: "admin" | "landing" | "setup" | "home";
  activeTab: HomeTab;
  setupComplete: boolean;
}

export function resolveInitialRoute(
  pathname: string,
  search: string,
  hash: string,
  persistedSetupComplete: boolean,
): InitialRoute {
  const params = new URLSearchParams(search);
  const alertParam = params.get("alert");
  const tabParam = params.get("tab");
  const checkoutParam = params.get("checkout");
  const normalizedHash = hash.replace(/^#/, "").toLowerCase();

  if (pathname === "/admin/pilot") {
    return {
      mode: "admin",
      activeTab: "alerts",
      setupComplete: persistedSetupComplete,
    };
  }

  // LINE Critical Alert deep-link bypasses setup and opens Live Alerts directly
  if (alertParam === "1" || tabParam === "alerts" || normalizedHash === "alerts") {
    return {
      mode: "home",
      activeTab: "alerts",
      setupComplete: persistedSetupComplete,
    };
  }

  // Stripe checkout return lands directly on Voice & Quota tab
  if (checkoutParam === "success" || checkoutParam === "cancel") {
    return {
      mode: "home",
      activeTab: "quota",
      setupComplete: persistedSetupComplete,
    };
  }

  if (persistedSetupComplete) {
    const initialTab: HomeTab =
      tabParam === "seniors" || tabParam === "quota" ? tabParam : "alerts";
    return {
      mode: "home",
      activeTab: initialTab,
      setupComplete: true,
    };
  }

  if (pathname === "/" || pathname === "/welcome") {
    return {
      mode: "landing",
      activeTab: "alerts",
      setupComplete: false,
    };
  }

  return {
    mode: "setup",
    activeTab: "alerts",
    setupComplete: false,
  };
}

function readPersistedSetupComplete(): boolean {
  try {
    return window.localStorage.getItem(SETUP_COMPLETE_STORAGE_KEY) === "true";
  } catch {
    return false;
  }
}

function writePersistedSetupComplete(completed: boolean): void {
  try {
    window.localStorage.setItem(SETUP_COMPLETE_STORAGE_KEY, completed ? "true" : "false");
  } catch {
    // Ignore storage unavailability in restricted webviews
  }
}

export interface AppProps {
  initialSetupComplete?: boolean;
}

export function App({ initialSetupComplete }: AppProps) {
  const persisted =
    typeof initialSetupComplete === "boolean"
      ? initialSetupComplete
      : readPersistedSetupComplete();
  const [setupComplete, setSetupComplete] = useState(persisted);

  const initialRoute = resolveInitialRoute(
    window.location.pathname,
    window.location.search,
    window.location.hash,
    setupComplete,
  );

  const [mode, setMode] = useState<"admin" | "landing" | "setup" | "home">(initialRoute.mode);
  const [setupStep, setSetupStep] = useState<SetupStep>(1);
  const [activeTab, setActiveTab] = useState<HomeTab>(initialRoute.activeTab);
  const [showVoiceSettings, setShowVoiceSettings] = useState(false);

  useEffect(() => {
    const syncRoute = () => {
      const route = resolveInitialRoute(
        window.location.pathname,
        window.location.search,
        window.location.hash,
        setupComplete,
      );
      setMode(route.mode);
      setSetupStep(1);
      setActiveTab(route.activeTab);
      setShowVoiceSettings(false);
    };

    window.addEventListener("popstate", syncRoute);
    return () => window.removeEventListener("popstate", syncRoute);
  }, [setupComplete]);

  const handleCompleteSetup = () => {
    writePersistedSetupComplete(true);
    setSetupComplete(true);
    setMode("home");
    setActiveTab("alerts");
  };

  const handleStartSetup = () => {
    window.history.pushState({}, "", "/setup");
    setMode("setup");
    setSetupStep(1);
  };

  const handleTabSelect = (tab: HomeTab) => {
    setShowVoiceSettings(false);
    setActiveTab(tab);
  };

  return (
    <div className="app-shell">
      <header className="app-header">
        <h1 className="app-brand">ผู้ช่วยกันมิจฉาชีพ</h1>
        <span className="status-chip">
          {mode === "admin"
            ? "พื้นที่ทีมงาน"
            : mode === "landing"
            ? "ดูแลคนที่คุณรัก"
            : mode === "setup"
              ? `ตั้งค่า ${setupStep}/2`
              : "พร้อมดูแล"}
        </span>
      </header>

      <main className="app-main">
        {mode === "admin" ? (
          <AdminPilotScreen />
        ) : mode === "landing" ? (
          <LandingScreen onStartSetup={handleStartSetup} />
        ) : mode === "setup" ? (
          <>
            <div className="stepper-wrap" aria-label={`ขั้นตอนที่ ${setupStep} จาก 2`}>
              <span className="stepper-label">ขั้นตอนที่ {setupStep} จาก 2</span>
              <div className="stepper" aria-hidden="true">
                <div className="step-dot done" />
                <div className={setupStep === 2 ? "step-dot done" : "step-dot"} />
              </div>
            </div>

            {setupStep === 1 ? (
              <OnboardingScreen
                isSetupMode
                onCompleted={() => setSetupStep(2)}
              />
            ) : (
              <>
                <SeniorsScreen
                  isSetupMode
                  onCompleted={handleCompleteSetup}
                />
                <button
                  type="button"
                  className="btn btn-outline"
                  onClick={() => setSetupStep(1)}
                >
                  ย้อนกลับไปขั้นตอนที่ 1
                </button>
              </>
            )}
          </>
        ) : (
          <>
            {activeTab === "alerts" && <LiveAlertsScreen />}
            {activeTab === "seniors" && <SeniorsScreen isSetupMode={false} />}
            {activeTab === "quota" &&
              (showVoiceSettings ? (
                <>
                  <OnboardingScreen
                    isSetupMode={false}
                    onCompleted={() => setShowVoiceSettings(false)}
                  />
                  <button
                    type="button"
                    className="btn btn-outline"
                    onClick={() => setShowVoiceSettings(false)}
                  >
                    กลับหน้าโควตา
                  </button>
                </>
              ) : (
                <QuotaScreen
                  onOpenVoiceSettings={() => setShowVoiceSettings(true)}
                />
              ))}
          </>
        )}
      </main>

      {mode === "home" && (
        <nav className="bottom-nav" aria-label="เมนูหลัก">
          <button
            type="button"
            className={activeTab === "alerts" ? "nav-tab active" : "nav-tab"}
            aria-current={activeTab === "alerts" ? "page" : undefined}
            onClick={() => handleTabSelect("alerts")}
          >
            เฝ้าระวัง
          </button>
          <button
            type="button"
            className={activeTab === "seniors" ? "nav-tab active" : "nav-tab"}
            aria-current={activeTab === "seniors" ? "page" : undefined}
            onClick={() => handleTabSelect("seniors")}
          >
            ผู้สูงอายุ
          </button>
          <button
            type="button"
            className={activeTab === "quota" ? "nav-tab active" : "nav-tab"}
            aria-current={activeTab === "quota" ? "page" : undefined}
            onClick={() => handleTabSelect("quota")}
          >
            เสียงและโควตา
          </button>
        </nav>
      )}
    </div>
  );
}

export default App;
