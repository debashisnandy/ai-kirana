/**
 * UI gallery (guide §4, dev only). Responsibility: render every §4
 * component once for visual comparison with the web gallery.
 * Must never: ship sample business data as real data.
 */
import React from "react";
import { ScrollView, Text, View } from "react-native";
import { font } from "../src/design/fonts";
import { color, fs, space } from "../src/design/tokens";
import { Button } from "../src/components/ui/Button";
import { Card } from "../src/components/ui/Card";
import { ConfidenceSticker } from "../src/components/ui/ConfidenceSticker";
import { EmptyState } from "../src/components/ui/EmptyState";
import { Field, Input } from "../src/components/ui/Field";
import { IconButton } from "../src/components/ui/IconButton";
import { Ledger } from "../src/components/ui/Ledger";
import { Notice } from "../src/components/ui/Notice";
import { ScoreBadge } from "../src/components/ui/ScoreBadge";
import { SegmentedTabs } from "../src/components/ui/SegmentedTabs";
import { Skeleton } from "../src/components/ui/Skeleton";
import { Spinner } from "../src/components/ui/Spinner";
import { Stamp } from "../src/components/ui/Stamp";
import { Stat } from "../src/components/ui/Stat";
import { Sticker } from "../src/components/ui/Sticker";
import { Waveform } from "../src/components/ui/Waveform";
import { PageHeader } from "../src/components/page-header/PageHeader";
import { KhataLine } from "../src/features/review/KhataLine";

/** Dev gallery screen (registered as /ui-gallery). */
export default function UiGallery(): React.JSX.Element {
  const [tab, setTab] = React.useState("a");
  if (!__DEV__) {
    return (
      <View style={{ flex: 1, padding: space[5] }}>
        <Text>Not available.</Text>
      </View>
    );
  }
  return (
    <ScrollView
      style={{ flex: 1, backgroundColor: color.surface }}
      contentContainerStyle={{ padding: space[4], gap: space[5] }}
    >
      <PageHeader title="UI Gallery" sub="Dev only — §4 components" />
      <Button label="Primary" icon="check" />
      <Button label="Secondary" variant="secondary" />
      <Button label="Danger" variant="danger" />
      <Button label="Ghost" variant="ghost" />
      <IconButton icon="mic" label="Record" />
      <Card>
        <Card.Header>Card header</Card.Header>
        <Card.Body>
          <Text style={{ fontFamily: font("body", 500), fontSize: fs[14] }}>
            Card body
          </Text>
        </Card.Body>
      </Card>
      <View style={{ flexDirection: "row", gap: space[3] }}>
        <Stat label="Khata Given" value="₹1,200" tone="highlight" />
        <Stat label="Needs Review" value="3" tone="attention" />
      </View>
      <Sticker tone="review">Needs Review</Sticker>
      <ConfidenceSticker confidence={0.45} />
      <ConfidenceSticker confidence={0.9} />
      <Ledger label="Gallery ledger">
        <Ledger.Row margin="02/12">
          <KhataLine
            entry={{
              id: "g1",
              customer: { id: "c1", name: "Suresh" },
              type: "CREDIT",
              amount: null,
              items: [{ name: "Rice", quantity: 2 }],
              excerpt: "Suresh rice nilo",
              confidence: 0.5,
            }}
          />
        </Ledger.Row>
      </Ledger>
      <Notice tone="warning">Warning notice</Notice>
      <Notice tone="error">Error notice</Notice>
      <EmptyState title="Nothing here" />
      <Skeleton rows={2} />
      <Spinner />
      <Stamp tone="paid">PAID</Stamp>
      <ScoreBadge score={72} label="/100" />
      <Field label="Email / Phone" hint="Hint text">
        <Input placeholder="you@shop.in" />
      </Field>
      <SegmentedTabs
        label="Gallery tabs"
        items={[
          { id: "a", label: "First" },
          { id: "b", label: "Second" },
        ]}
        value={tab}
        onChange={setTab}
      />
      <Waveform bars={24} active={false} />
    </ScrollView>
  );
}
