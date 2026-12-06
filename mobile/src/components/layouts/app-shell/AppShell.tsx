/**
 * AppShell (guide §5). Responsibility: the khata book — red binding,
 * header with DateStamp/LanguageSelect/Process Now, web folder tabs,
 * book page, native bottom bar, More dialog.
 * Must never: contain screen data logic, use elevation/blur, or hide the
 * recording indicator while recording.
 */
import { useRouter, usePathname } from "expo-router";
import React, { useState } from "react";
import {
  Platform,
  Pressable,
  ScrollView,
  Text,
  View,
  useWindowDimensions,
} from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { DECORATIVE } from "../../../design/decorative";
import { font } from "../../../design/fonts";
import { hardShadow } from "../../../design/shadow";
import { border, color, fs, radius, space, tap } from "../../../design/tokens";
import { useSession } from "../../../features/auth/session";
import { formatDurationSec } from "../../../lib/helpers";
import { useLanguage } from "../../../lib/i18n";
import { LanguageSelect } from "../../language-select/LanguageSelect";
import { Button } from "../../ui/Button";
import { Dialog } from "../../ui/Dialog";
import { Icon } from "../../ui/Icon";
import { BottomNav } from "./BottomNav";
import { DateStamp } from "./DateStamp";
import { FolderTabs } from "./FolderTabs";

const TABS = [
  {
    id: "index",
    route: "/(shop)",
    icon: "home" as const,
    key: "nav.dashboard",
    barKey: "nav.today",
  },
  {
    id: "record",
    route: "/(shop)/record",
    icon: "mic" as const,
    key: "nav.device",
    barKey: "nav.device",
  },
  {
    id: "review",
    route: "/(shop)/review",
    icon: "check" as const,
    key: "nav.review",
    barKey: "nav.review",
  },
  {
    id: "dues",
    route: "/(shop)/dues",
    icon: "khata" as const,
    key: "nav.khata",
    barKey: "nav.khata",
  },
];

/** Current tab id from the pathname. */
export function tabFromPath(pathname: string): string {
  if (pathname.includes("record")) return "record";
  if (pathname.includes("review")) return "review";
  if (pathname.includes("dues")) return "dues";
  return "index";
}

/**
 * Book shell. Side effects: navigation via expo-router; Process Now runs
 * the injected handler (shared header button, guide §5.1/§8.3).
 */
export function AppShell({
  children,
  onProcessNow,
  processBusy = false,
}: {
  children: React.ReactNode;
  onProcessNow?: () => void;
  processBusy?: boolean;
}): React.JSX.Element {
  const router = useRouter();
  const pathname = usePathname();
  const insets = useSafeAreaInsets();
  const { width } = useWindowDimensions();
  const { shop, logout, isRecording, elapsedSec } = useSession();
  const { t, lang } = useLanguage();
  const [moreOpen, setMoreOpen] = useState(false);
  const current = tabFromPath(pathname);
  const isWeb = Platform.OS === "web";
  const isTablet = width >= 768;
  const gutter = Math.max(space[3], insets.left, insets.right);
  const tz = shop?.timezone ?? "Asia/Kolkata";

  const navigate = (id: string) => {
    const tab = TABS.find((x) => x.id === id);
    if (tab) router.push(tab.route as never);
  };

  return (
    <View style={{ flex: 1, backgroundColor: color.binding }}>
      <View
        style={{
          paddingTop: Math.max(space[4], insets.top),
          paddingBottom: space[4],
          paddingHorizontal: gutter,
          gap: space[3],
        }}
      >
        <View
          style={{
            flexDirection: "row",
            alignItems: "center",
            flexWrap: "wrap",
            gap: space[2],
          }}
        >
          <Text
            style={{
              fontFamily: font("body", 800),
              fontSize: fs[24],
              letterSpacing: -0.48,
              color: color.onBinding,
            }}
          >
            {shop?.name ?? ""}
          </Text>
          <Text
            accessibilityElementsHidden
            importantForAccessibility="no-hide-descendants"
            style={{
              fontFamily: font("bangla", 400),
              fontSize: fs[17],
              color: color.onBinding,
            }}
          >
            {DECORATIVE.haalKhata}
          </Text>
          <DateStamp timezone={tz} lang={lang} />
          {isRecording ? (
            <View
              testID="recording-indicator"
              accessibilityLiveRegion="polite"
              style={{
                flexDirection: "row",
                alignItems: "center",
                gap: space[1],
              }}
            >
              <View
                style={{
                  width: space[2],
                  height: space[2],
                  borderRadius: radius.pill,
                  backgroundColor: color.onBinding,
                }}
              />
              <Text
                style={{
                  fontFamily: font("mono", 600),
                  fontSize: fs[13],
                  color: color.onBinding,
                  fontVariant: ["tabular-nums"],
                }}
              >
                {formatDurationSec(elapsedSec)}
              </Text>
            </View>
          ) : null}
        </View>
        <View
          style={{ flexDirection: "row", gap: space[2], alignItems: "center" }}
        >
          <LanguageSelect />
          <View style={{ flex: 1 }}>
            <Button
              label={t("dash.processNow")}
              icon="play"
              loading={processBusy}
              block
              onPress={onProcessNow}
              testID="process-now"
            />
          </View>
          {isWeb ? (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={t("nav.logout")}
              onPress={() => void logout()}
              style={{
                width: tap.min,
                height: tap.min,
                alignItems: "center",
                justifyContent: "center",
                backgroundColor: color.surfaceRaised,
                borderWidth: border.w,
                borderColor: color.border,
                borderRadius: radius.md,
                ...hardShadow("sm"),
              }}
            >
              <Icon name="logout" size="md" />
            </Pressable>
          ) : null}
        </View>
      </View>

      {isWeb ? (
        <View style={{ paddingHorizontal: gutter }}>
          <FolderTabs
            label={t("nav.pages")}
            items={TABS.map((x) => ({
              id: x.id,
              label: t(x.key),
              icon: x.icon,
            }))}
            current={current}
            onNavigate={navigate}
          />
        </View>
      ) : null}

      <View
        style={{
          flex: 1,
          marginHorizontal: gutter,
          backgroundColor: color.surface,
          borderWidth: border.w,
          borderColor: color.border,
          borderTopLeftRadius: isWeb ? 0 : radius.lg,
          borderTopRightRadius: radius.lg,
          borderBottomLeftRadius: radius.lg,
          borderBottomRightRadius: radius.lg,
          ...hardShadow("md"),
        }}
      >
        <ScrollView
          key={current}
          contentContainerStyle={{
            padding: isTablet ? space[6] : space[3],
            gap: space[5],
            paddingBottom: space[6],
          }}
        >
          {children}
        </ScrollView>
      </View>

      {!isWeb ? (
        <BottomNav
          items={[
            ...TABS.map((x) => ({
              id: x.id,
              label: t(x.barKey),
              icon: x.icon,
            })),
            { id: "more", label: t("nav.more"), icon: "more" as const },
          ]}
          current={current}
          onNavigate={(id) => {
            if (id === "more") setMoreOpen(true);
            else navigate(id);
          }}
        />
      ) : null}

      <Dialog
        open={moreOpen}
        onClose={() => setMoreOpen(false)}
        title={t("nav.more")}
      >
        <View style={{ gap: space[2] }}>
          {TABS.map((x) => (
            <Pressable
              key={x.id}
              accessibilityRole="button"
              onPress={() => {
                setMoreOpen(false);
                navigate(x.id);
              }}
              style={{
                minHeight: tap.min,
                justifyContent: "center",
                paddingHorizontal: space[3],
                backgroundColor:
                  x.id === current ? color.highlight : color.surfaceRaised,
                borderWidth: border.w,
                borderColor: color.border,
                borderRadius: radius.md,
                ...hardShadow("sm"),
              }}
            >
              <Text
                style={{
                  fontFamily: font("body", 700),
                  fontSize: fs[15],
                  color: color.text,
                }}
              >
                {t(x.key)}
              </Text>
            </Pressable>
          ))}
          <Pressable
            accessibilityRole="button"
            onPress={() => {
              setMoreOpen(false);
              void logout();
            }}
            style={{
              minHeight: tap.min,
              flexDirection: "row",
              alignItems: "center",
              gap: space[2],
              paddingHorizontal: space[3],
              backgroundColor: color.surfaceRaised,
              borderWidth: border.w,
              borderColor: color.border,
              borderRadius: radius.md,
              ...hardShadow("sm"),
            }}
          >
            <Icon name="logout" size="md" />
            <Text
              style={{
                fontFamily: font("body", 700),
                fontSize: fs[15],
                color: color.text,
              }}
            >
              {t("nav.logout")}
            </Text>
          </Pressable>
        </View>
      </Dialog>
    </View>
  );
}
