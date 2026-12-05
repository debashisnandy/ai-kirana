/**
 * LanguageSelect (guide §5.1). Responsibility: white select-like button
 * opening a Dialog list of shipped languages.
 * Must never: list an unshipped language.
 */
import React, { useState } from "react";
import { Pressable, Text, View } from "react-native";
import { font } from "../../design/fonts";
import { hardShadow } from "../../design/shadow";
import { border, color, fs, radius, space, tap } from "../../design/tokens";
import { SHIPPED_LANGUAGES, useLanguage } from "../../lib/i18n";
import { Dialog } from "../ui/Dialog";

/** Language picker (button + dialog list). */
export function LanguageSelect({
  testID,
}: {
  testID?: string;
}): React.JSX.Element {
  const { lang, setLang, t } = useLanguage();
  const [open, setOpen] = useState(false);
  const current =
    SHIPPED_LANGUAGES.find((l) => l.code === lang) ?? SHIPPED_LANGUAGES[0];
  return (
    <>
      <Pressable
        testID={testID ?? "language-select"}
        accessibilityRole="button"
        accessibilityLabel={t("nav.language")}
        onPress={() => setOpen(true)}
        style={{
          minHeight: tap.min,
          justifyContent: "center",
          paddingHorizontal: space[3],
          backgroundColor: color.surfaceRaised,
          borderWidth: border.w,
          borderColor: color.border,
          borderRadius: radius.md,
          ...hardShadow("md"),
        }}
      >
        <Text
          style={{
            fontFamily: font("body", 700),
            fontSize: fs[14],
            color: color.text,
          }}
        >
          {current?.label ?? lang}
        </Text>
      </Pressable>
      <Dialog
        open={open}
        onClose={() => setOpen(false)}
        title={t("nav.language")}
      >
        <View style={{ gap: space[2] }}>
          {SHIPPED_LANGUAGES.map((l) => (
            <Pressable
              key={l.code}
              accessibilityRole="button"
              onPress={() => {
                setLang(l.code);
                setOpen(false);
              }}
              style={{
                minHeight: tap.min,
                justifyContent: "center",
                paddingHorizontal: space[3],
                backgroundColor:
                  l.code === lang ? color.highlight : color.surfaceRaised,
                borderWidth: border.w,
                borderColor: color.border,
                borderRadius: radius.md,
              }}
            >
              <Text
                style={{
                  fontFamily: font("body", 700),
                  fontSize: fs[15],
                  color: color.text,
                }}
              >
                {l.label}
              </Text>
            </Pressable>
          ))}
        </View>
      </Dialog>
    </>
  );
}
