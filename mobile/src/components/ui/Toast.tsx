/**
 * Toast (guide §4). Responsibility: transient bottom-centred messages with
 * tone backgrounds; errors never auto-dismiss.
 * Must never: hide an error silently or cover the bottom bar.
 */
import React, {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useRef,
  useState,
} from "react";
import { Pressable, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { font } from "../../design/fonts";
import { hardShadow } from "../../design/shadow";
import { border, color, fs, radius, space, tap } from "../../design/tokens";

/** Toast tones; background mapping is exact web parity (guide §4). */
export type ToastTone = "success" | "error" | "info";

const BG: Record<ToastTone, string> = {
  success: color.okBg,
  error: color.dangerBg,
  info: color.reviewBg,
};

/** One visible toast. */
export interface ToastItem {
  id: number;
  message: string;
  tone: ToastTone;
  actionLabel?: string;
  onAction?: () => void;
}

/** Imperative toast API (web ToastApi parity). */
export interface ToastApi {
  show: (message: string, tone?: ToastTone) => void;
  success: (message: string) => void;
  error: (message: string) => void;
  dismiss: () => void;
}

const Ctx = createContext<ToastApi>({
  show: () => {},
  success: () => {},
  error: () => {},
  dismiss: () => {},
});

/** Access the toast API. */
export const useToast = (): ToastApi => useContext(Ctx);

/** Auto-dismiss delays (ms): default 4000, action 10000, errors never. */
export const TOAST_AUTO_MS = 4000;

/** Toast provider + renderer (slides above the bottom bar + safe area). */
export function ToastProvider({
  children,
}: {
  children: React.ReactNode;
}): React.JSX.Element {
  const insets = useSafeAreaInsets();
  const [toast, setToast] = useState<ToastItem | null>(null);
  const idRef = useRef(0);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const dismiss = useCallback(() => {
    if (timer.current) clearTimeout(timer.current);
    setToast(null);
  }, []);
  const show = useCallback(
    (
      message: string,
      tone: ToastTone = "info",
      actionLabel?: string,
      onAction?: () => void,
    ) => {
      if (timer.current) clearTimeout(timer.current);
      idRef.current += 1;
      setToast({ id: idRef.current, message, tone, actionLabel, onAction });
      if (tone !== "error") {
        timer.current = setTimeout(
          dismiss,
          actionLabel ? 10000 : TOAST_AUTO_MS,
        );
      }
    },
    [dismiss],
  );
  const api = useMemo<ToastApi>(
    () => ({
      show: (m, t) => show(m, t),
      success: (m) => show(m, "success"),
      error: (m) => show(m, "error"),
      dismiss,
    }),
    [show, dismiss],
  );
  return (
    <Ctx.Provider value={api}>
      {children}
      {toast ? (
        <View
          testID="toast"
          accessibilityRole="alert"
          style={{
            position: "absolute",
            left: 0,
            right: 0,
            bottom: insets.bottom + space[4],
            alignItems: "center",
            paddingHorizontal: space[4],
          }}
        >
          <View
            style={{
              width: "92%",
              maxWidth: 420,
              flexDirection: "row",
              alignItems: "center",
              gap: space[2],
              backgroundColor: BG[toast.tone],
              borderWidth: border.w,
              borderColor: color.border,
              borderRadius: radius.md,
              padding: space[3],
              ...hardShadow("md"),
            }}
          >
            <Text
              style={{
                flex: 1,
                fontFamily: font("body", 700),
                fontSize: fs[14],
                color: color.text,
              }}
            >
              {toast.message}
            </Text>
            {toast.actionLabel ? (
              <Pressable
                accessibilityRole="button"
                onPress={() => {
                  toast.onAction?.();
                  dismiss();
                }}
                style={{
                  minHeight: tap.sm,
                  justifyContent: "center",
                  borderWidth: border.thin,
                  borderColor: color.border,
                  borderRadius: radius.sm,
                  paddingHorizontal: space[2],
                }}
              >
                <Text
                  style={{
                    fontFamily: font("body", 700),
                    fontSize: fs[13],
                    color: color.text,
                  }}
                >
                  {toast.actionLabel}
                </Text>
              </Pressable>
            ) : null}
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Dismiss"
              onPress={dismiss}
              style={{
                minHeight: tap.sm,
                justifyContent: "center",
                borderWidth: border.thin,
                borderColor: color.border,
                borderRadius: radius.sm,
                paddingHorizontal: space[2],
              }}
            >
              <Text
                style={{
                  fontFamily: font("body", 700),
                  fontSize: fs[13],
                  color: color.text,
                }}
              >
                ×
              </Text>
            </Pressable>
          </View>
        </View>
      ) : null}
    </Ctx.Provider>
  );
}
