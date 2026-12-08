import { CSSProperties, FormEvent, useEffect, useRef, useState } from "react";
import { submitWaitlist, WaitlistContactType } from "../../api/client";
import "./LandingScreen.css";

type VoiceSample = "scam" | "family";

const voiceSamples: Record<VoiceSample, { label: string; text: string }> = {
  scam: {
    label: "เสียงจากมิจฉาชีพ",
    text: "คุณแม่คะ หนูมีเรื่องด่วน ช่วยโอนเงินให้หนูก่อนได้ไหมคะ",
  },
  family: {
    label: "เสียงเตือนจากครอบครัว",
    text: "คุณแม่คะ อย่าเพิ่งโอนเงินนะคะ วางสายแล้วโทรกลับหาหนูก่อนค่ะ",
  },
};

interface LandingPageProps {
  onStartSetup: () => void;
}

export function LandingScreen({ onStartSetup }: LandingPageProps) {
  const [selectedSample, setSelectedSample] = useState<VoiceSample>("scam");
  const [isPreviewPlaying, setIsPreviewPlaying] = useState(false);
  const [contactType, setContactType] = useState<WaitlistContactType>("email");
  const [contactValue, setContactValue] = useState("");
  const [note, setNote] = useState("");
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [waitlistMessage, setWaitlistMessage] = useState("");
  const previewTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => () => {
    if (previewTimer.current) clearTimeout(previewTimer.current);
    if ("speechSynthesis" in window) window.speechSynthesis.cancel();
  }, []);

  function stopPreview() {
    if (previewTimer.current) clearTimeout(previewTimer.current);
    previewTimer.current = null;
    if ("speechSynthesis" in window) window.speechSynthesis.cancel();
    setIsPreviewPlaying(false);
  }

  function playSelectedSample() {
    if (isPreviewPlaying) {
      stopPreview();
      return;
    }

    setIsPreviewPlaying(true);
    if ("speechSynthesis" in window && "SpeechSynthesisUtterance" in window) {
      const utterance = new SpeechSynthesisUtterance(voiceSamples[selectedSample].text);
      utterance.lang = "th-TH";
      utterance.onend = stopPreview;
      utterance.onerror = stopPreview;
      window.speechSynthesis.cancel();
      window.speechSynthesis.speak(utterance);
    }

    // Keep the transcript animation finite if speech synthesis is unavailable or never fires onend.
    previewTimer.current = setTimeout(stopPreview, 8000);
  }

  async function handleWaitlistSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setIsSubmitting(true);
    setWaitlistMessage("");
    try {
      await submitWaitlist({
        contact_type: contactType,
        contact_value: contactValue.trim(),
        note: note.trim() || undefined,
      });
      setWaitlistMessage("ลงทะเบียนความสนใจเรียบร้อยแล้ว");
      setContactValue("");
      setNote("");
    } catch {
      setWaitlistMessage("ส่งข้อมูลไม่สำเร็จ กรุณาตรวจสอบการเชื่อมต่อแล้วลองอีกครั้ง");
    } finally {
      setIsSubmitting(false);
    }
  }

  const contactPattern = contactType === "phone"
    ? "(?:0[689][0-9]{8}|\\+66[689][0-9]{8})"
    : contactType === "line"
      ? "[A-Za-z0-9._-]{2,64}"
      : undefined;
  const contactLabel = contactType === "phone" ? "เบอร์โทรศัพท์" : contactType === "line" ? "LINE ID" : "อีเมล";

  return (
    <div className="landing-page">
      <section className="landing-hero" aria-labelledby="landing-title">
        <p className="landing-eyebrow">ผู้ช่วยกันมิจฉาชีพสำหรับครอบครัว</p>
        <h2 id="landing-title">ปกป้องคนที่คุณรักจากสายหลอกลวง</h2>
        <p className="landing-lede">
          ช่วยให้ผู้สูงอายุหยุดคิดก่อนโอน และติดต่อครอบครัวได้ทันทีเมื่อเจอสายที่น่าสงสัย
        </p>
        <button className="btn btn-primary landing-cta" type="button" onClick={onStartSetup}>
          เริ่มทดลองฟรี 14 วัน
        </button>
        <p className="landing-reassurance">ตั้งค่าได้ทีละขั้น ใช้เวลาไม่นาน</p>
      </section>

      <section className="landing-card voice-preview" aria-label="ตัวอย่างเสียงแจ้งเตือน">
        <div>
          <p className="landing-eyebrow">ลองฟังตัวอย่าง</p>
          <h3>ฟังให้เห็นความต่าง ก่อนรับสาย</h3>
        </div>
        <div className="voice-sample-options" role="group" aria-label="เลือกข้อความตัวอย่าง">
          {(Object.keys(voiceSamples) as VoiceSample[]).map((sample) => (
            <button
              aria-pressed={selectedSample === sample}
              className={selectedSample === sample ? "voice-sample-option selected" : "voice-sample-option"}
              key={sample}
              onClick={() => {
                if (selectedSample !== sample) stopPreview();
                setSelectedSample(sample);
              }}
              type="button"
            >
              {voiceSamples[sample].label}
            </button>
          ))}
        </div>
        <blockquote
          aria-label={voiceSamples[selectedSample].text}
          className={isPreviewPlaying ? "voice-sample-quote is-speaking" : "voice-sample-quote"}
        >
          <span aria-hidden="true">“</span>
          <span aria-hidden="true">
            {voiceSamples[selectedSample].text.split(" ").map((word, index, words) => (
              <span
                className="voice-word"
                key={`${word}-${index}`}
                style={{ "--word-index": index } as CSSProperties}
              >
                {word}{index < words.length - 1 ? " " : ""}
              </span>
            ))}
          </span>
          <span aria-hidden="true">”</span>
        </blockquote>
        <button className="btn btn-outline" aria-pressed={isPreviewPlaying} onClick={playSelectedSample} type="button">
          {isPreviewPlaying ? "หยุดตัวอย่างเสียง" : "เล่นตัวอย่างเสียง"}
        </button>
        <p className="landing-reassurance" role="status">
          {isPreviewPlaying ? "กำลังอ่านตัวอย่างข้อความ" : "เสียงสังเคราะห์จากเบราว์เซอร์ ไม่ใช่เสียงบันทึกจริง"}
        </p>
      </section>

      <section className="landing-trust" aria-labelledby="landing-trust-title">
        <h3 id="landing-trust-title">ข้อมูลเสียงอยู่ในการควบคุมของคุณ</h3>
        <ul className="trust-badges">
          <li>ลบไฟล์เสียงต้นฉบับทันทีหลังสร้างเสร็จ ตามแนวทาง PDPA ม.26</li>
          <li>ลบโปรไฟล์เสียงได้ทุกเมื่อ</li>
          <li>ไม่บันทึกเสียงสนทนาระหว่างสาย</li>
        </ul>
      </section>

      <section className="landing-card pricing-card" aria-labelledby="landing-pricing-title">
        <p className="landing-eyebrow">เริ่มใช้งานได้ทันที</p>
        <h3 id="landing-pricing-title">ราคาโปร่งใส</h3>
        <div className="pricing-price">ฟรี <span>฿0 / เดือน</span></div>
        <p className="pricing-price">แพ็กเกจ Plus <span>฿149 / เดือน</span></p>
        <ul>
          <li>ทดลองใช้ฟรี 14 วัน ก่อนเริ่มคิดค่าบริการ</li>
          <li>คัดกรองสายได้ 60 นาทีต่อเดือน</li>
          <li>แจ้งเตือนครอบครัวเมื่อพบความเสี่ยง</li>
        </ul>
        <p className="landing-reassurance">ยกเลิกได้ทุกเมื่อ ดูราคาและเงื่อนไขก่อนยืนยัน</p>
        <button className="btn btn-primary" onClick={onStartSetup} type="button">เริ่มทดลองฟรี 14 วัน</button>
      </section>

      <section className="landing-card waitlist-card" aria-labelledby="landing-waitlist-title">
        <h3 id="landing-waitlist-title">รับข่าวสารการเปิดให้บริการ</h3>
        <p>เลือกช่องทางที่สะดวก เพื่อให้ทีมงานติดต่อกลับ</p>
        <form aria-label="ลงทะเบียนรับข่าวสาร" onSubmit={handleWaitlistSubmit}>
          <label className="field-label" htmlFor="waitlist-contact-type">ช่องทางติดต่อ</label>
          <select
            className="input"
            id="waitlist-contact-type"
            name="contact_type"
            onChange={(event) => {
              setContactType(event.target.value as WaitlistContactType);
              setContactValue("");
            }}
            value={contactType}
          >
            <option value="email">อีเมล</option>
            <option value="phone">เบอร์โทรศัพท์</option>
            <option value="line">LINE ID</option>
          </select>
          <label className="field-label" htmlFor="waitlist-contact-value">{contactLabel}</label>
          <input
            autoComplete={contactType === "email" ? "email" : contactType === "phone" ? "tel" : "off"}
            className="input"
            id="waitlist-contact-value"
            inputMode={contactType === "phone" ? "tel" : contactType === "email" ? "email" : "text"}
            maxLength={contactType === "line" ? 64 : 254}
            name="contact_value"
            onChange={(event) => setContactValue(event.target.value)}
            pattern={contactPattern}
            required
            title={contactType === "phone" ? "กรอกเบอร์มือถือไทย 10 หลัก หรือ +66 ตามด้วยเบอร์มือถือ 9 หลัก" : contactType === "line" ? "LINE ID มี 2–64 ตัวอักษร ใช้ a-z, 0-9, จุด ขีดกลาง หรือขีดล่าง" : undefined}
            type={contactType === "email" ? "email" : "text"}
            value={contactValue}
          />
          <label className="field-label" htmlFor="waitlist-note">ข้อความเพิ่มเติม (ไม่บังคับ)</label>
          <textarea className="input" id="waitlist-note" maxLength={500} name="note" onChange={(event) => setNote(event.target.value)} value={note} />
          <button className="btn btn-outline" disabled={isSubmitting} type="submit">
            {isSubmitting ? "กำลังส่งข้อมูล…" : "ลงทะเบียนรอรับข่าวสาร"}
          </button>
        </form>
        {waitlistMessage && <p className="waitlist-status" role="status">{waitlistMessage}</p>}
      </section>
    </div>
  );
}
