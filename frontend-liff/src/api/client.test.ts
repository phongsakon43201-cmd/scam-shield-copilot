import { afterEach, describe, expect, it, vi } from "vitest";
import { getApiBaseUrl } from "./client";

afterEach(() => {
  vi.unstubAllEnvs();
});

describe("getApiBaseUrl", () => {
  it("trims trailing slashes from an explicitly configured API URL", () => {
    vi.stubEnv("VITE_API_BASE_URL", "https://api.example.com/");
    vi.stubEnv("PROD", true);
    vi.stubEnv("DEV", false);

    expect(getApiBaseUrl()).toBe("https://api.example.com");
  });

  it("uses same-origin requests when the API URL is empty in production", () => {
    vi.stubEnv("VITE_API_BASE_URL", "");
    vi.stubEnv("PROD", true);
    vi.stubEnv("DEV", false);

    expect(getApiBaseUrl()).toBe("");
  });

  it("uses same-origin requests when the API URL is unset in production", () => {
    vi.stubEnv("VITE_API_BASE_URL", "");
    delete (import.meta.env as unknown as Record<string, string | undefined>)["VITE_API_BASE_URL"];
    vi.stubEnv("PROD", true);
    vi.stubEnv("DEV", false);

    expect(getApiBaseUrl()).toBe("");
  });

  it("uses localhost when the API URL is empty in local development", () => {
    vi.stubEnv("VITE_API_BASE_URL", "");
    vi.stubEnv("PROD", false);
    vi.stubEnv("DEV", true);

    expect(getApiBaseUrl()).toBe("http://localhost:8080");
  });

  it("uses localhost when the API URL is unset in local development", () => {
    vi.stubEnv("VITE_API_BASE_URL", "");
    delete (import.meta.env as unknown as Record<string, string | undefined>)["VITE_API_BASE_URL"];
    vi.stubEnv("PROD", false);
    vi.stubEnv("DEV", true);

    expect(getApiBaseUrl()).toBe("http://localhost:8080");
  });
});
