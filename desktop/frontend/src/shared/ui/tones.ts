/** Ý nghĩa của một nhãn trạng thái hoặc lời báo. */
export type Tone = "neutral" | "success" | "warning" | "danger";

export const tones: Record<Tone, string> = {
  neutral: "bg-surface text-muted",
  success: "bg-success-tint text-success",
  warning: "bg-warning-tint text-warning",
  danger: "bg-danger-tint text-danger",
};
