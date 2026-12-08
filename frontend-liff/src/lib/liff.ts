import liff from "@line/liff";

export type LiffInitialization = {
  initialized: boolean;
  inClient: boolean;
  mode: "browser" | "liff";
};

const browserMode: LiffInitialization = {
  initialized: false,
  inClient: false,
  mode: "browser",
};

export async function initLiffIfConfigured(): Promise<LiffInitialization> {
  const liffId = import.meta.env.VITE_LIFF_ID?.trim();
  if (!liffId) return browserMode;

  try {
    await liff.init({ liffId });
    return {
      initialized: true,
      inClient: liff.isInClient(),
      mode: "liff",
    };
  } catch (error) {
    console.warn("LIFF initialization failed; continuing in browser mode.", error);
    return browserMode;
  }
}
