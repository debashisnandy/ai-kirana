import { useState } from "react";
import { Button } from "@/components/ui/button/button";
import { Card } from "@/components/ui/card/card";
import { Dialog } from "@/components/ui/dialog/dialog";
import { EmptyState } from "@/components/ui/empty-state/empty-state";
import { Field } from "@/components/ui/field/field";
import { FolderTabs } from "@/components/ui/folder-tabs/folder-tabs";
import { Icon } from "@/components/ui/icon/icon";
import { IconButton } from "@/components/ui/icon-button/icon-button";
import { Input } from "@/components/ui/input/input";
import { Ledger } from "@/components/ui/ledger/ledger";
import { Notice } from "@/components/ui/notice/notice";
import { ScoreBadge } from "@/components/ui/score-badge/score-badge";
import { SegmentedTabs } from "@/components/ui/segmented-tabs/segmented-tabs";
import { Select } from "@/components/ui/select/select";
import { Skeleton } from "@/components/ui/skeleton/skeleton";
import { Spinner } from "@/components/ui/spinner/spinner";
import { Stamp } from "@/components/ui/stamp/stamp";
import { Stat } from "@/components/ui/stat/stat";
import { Sticker } from "@/components/ui/sticker/sticker";
import { Textarea } from "@/components/ui/textarea/textarea";
import { useToast } from "@/components/ui/toast/toast-context";
import { Waveform } from "@/components/ui/waveform/waveform";

const wrap = {
  maxWidth: 1100,
  margin: "0 auto",
  padding: 16,
  display: "flex",
  flexDirection: "column" as const,
  gap: 24,
  boxSizing: "border-box" as const,
  width: "100%",
};
const row = {
  display: "flex",
  gap: 12,
  flexWrap: "wrap" as const,
  alignItems: "center",
};

/** Dev-only design gallery: every UI component and variant on one page. */
export function UiGalleryRoute() {
  const toast = useToast();
  const [dialogOpen, setDialogOpen] = useState(false);
  const [folder, setFolder] = useState("today");
  const [period, setPeriod] = useState("DAILY");
  const [stampKey, setStampKey] = useState(0);
  const [buttonKey, setButtonKey] = useState(0);
  const [dialogKey, setDialogKey] = useState(0);
  return (
    <main style={wrap}>
      <h1>UI Gallery (dev only)</h1>

      <section>
        <h2>Button / IconButton / press motion</h2>
        <div style={row} key={buttonKey}>
          <Button variant="primary">Primary</Button>
          <Button variant="secondary">Secondary</Button>
          <Button variant="danger">Danger</Button>
          <Button variant="ghost">Ghost</Button>
          <Button size="sm">Small</Button>
          <Button loading>Loading</Button>
          <Button icon="check">With icon</Button>
          <IconButton icon="close" label="Close" />
          <IconButton icon="settings" label="Settings" variant="primary" />
        </div>
        <p>Press a button to feel the 3px press.</p>
        <Button size="sm" variant="secondary" onClick={() => setButtonKey((k) => k + 1)}>Replay button motion</Button>
      </section>

      <section>
        <h2>Icons</h2>
        <div style={row}>
          {(
            [
              "home",
              "mic",
              "book",
              "khata",
              "cart",
              "demand",
              "chat",
              "chart",
              "reports",
              "settings",
              "logout",
              "check",
              "alert",
              "info",
              "close",
              "spinner",
            ] as const
          ).map((n) => (
            <span
              key={n}
              style={{
                display: "inline-flex",
                flexDirection: "column",
                alignItems: "center",
                gap: 4,
              }}
            >
              <Icon name={n} label={n} />
              <small>{n}</small>
            </span>
          ))}
        </div>
      </section>

      <section>
        <h2>Sticker / Stat / ScoreBadge / Stamp</h2>
        <div style={row}>
          <Sticker tone="check">Check</Sticker>
          <Sticker tone="ok">OK</Sticker>
          <Sticker tone="review">Review</Sticker>
          <Sticker tone="danger">Danger</Sticker>
          <Sticker tone="info">Info</Sticker>
          <Sticker tone="neutral">Neutral</Sticker>
        </div>
        <div style={row}>
          <Stat label="Plain" value="₹1,240" sub="today" />
          <Stat
            tone="highlight"
            label="Khata given"
            value="₹4,210"
            sub="today"
          />
          <Stat tone="ok" label="Recovered" value="₹1,850" sub="today" />
          <Stat tone="info" label="Open dues" value="18" sub="customers" />
          <Stat
            tone="attention"
            label="Needs review"
            value="3"
            sub="check these"
          />
          <ScoreBadge score={72} label="Score" />
          <span key={stampKey}>
            <Stamp enter>PAID</Stamp>{" "}
            <Stamp tone="closed" size="lg" enter>
              DAY CLOSED
            </Stamp>
          </span>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => setStampKey((k) => k + 1)}
          >
            Replay stamp
          </Button>
        </div>
      </section>

      <section>
        <h2>Card / Notice / EmptyState / Skeleton / Spinner</h2>
        <Card>
          <Card.Header>Ledger card</Card.Header>
          <Card.Body>
            Card body composed as a child, not configured by props.
          </Card.Body>
        </Card>
        <Notice tone="warning">Load failed — showing demo data.</Notice>
        <Notice tone="error">Could not load the ledger.</Notice>
        <Notice tone="info">Shop is open.</Notice>
        <EmptyState title="No entries yet">
          Entries appear after recording.
        </EmptyState>
        <Skeleton rows={3} />
        <Spinner /> <Spinner size="lg" label="Loading large" />
      </section>

      <section>
        <h2>Fields</h2>
        <Field label="Shop name" htmlFor="g-name">
          <Input id="g-name" placeholder="Mondal Store" />
        </Field>
        <Field label="Language" htmlFor="g-lang">
          <Select id="g-lang">
            <option>English</option>
            <option>Bangla</option>
          </Select>
        </Field>
        <Field
          label="Notes"
          htmlFor="g-notes"
          error="Notes are required in this demo"
        >
          <Textarea id="g-notes" invalid />
        </Field>
      </section>

      <section>
        <h2>Tabs</h2>
        <FolderTabs
          label="Sections"
          current={folder}
          onNavigate={(id, e) => {
            e.preventDefault(); // the gallery stays on #/ui
            setFolder(id);
          }}
          items={[
            { id: "today", href: "#/", label: "Today", icon: "home" },
            { id: "khata", href: "#/khata", label: "Khata", icon: "book" },
            { id: "demand", href: "#/demand", label: "Demand", icon: "cart" },
          ]}
        />
        <SegmentedTabs
          label="Period"
          value={period}
          onChange={setPeriod}
          items={[
            { id: "DAILY", label: "Daily" },
            { id: "WEEKLY", label: "Weekly" },
            { id: "MONTHLY", label: "Monthly" },
          ]}
        />
      </section>

      <section>
        <h2>Ledger / Waveform</h2>
        <Ledger label="Entries">
          <Ledger.Head margin="Time">Customer — amount</Ledger.Head>
          <Ledger.Row entryId="1" margin="2:42">
            Rina — ₹640 due
          </Ledger.Row>
          <Ledger.Row entryId="2" margin="3:35">
            Abdul — ₹200 paid
          </Ledger.Row>
        </Ledger>
        <p>Static waveform:</p>
        <Waveform />
        <p>Recording waveform:</p>
        <Waveform active />
      </section>

      <section>
        <h2>Toast (replay)</h2>
        <div style={row}>
          <Button size="sm" onClick={() => toast.success("Marked ₹640 paid")}>
            Replay success toast
          </Button>
          <Button
            size="sm"
            variant="danger"
            onClick={() => toast.error("Process failed: server unreachable")}
          >
            Replay error toast
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={() =>
              toast.show({ tone: "info", message: "Shop is open" })
            }
          >
            Replay info toast
          </Button>
        </div>
      </section>

      <section>
        <h2>Dialog (replay)</h2>
        <div style={row}>
          <Button
            size="sm"
            onClick={() => {
              setDialogKey((k) => k + 1);
              setDialogOpen(true);
            }}
          >
            Replay dialog
          </Button>
        </div>
        <Dialog
          key={dialogKey}
          open={dialogOpen}
          onClose={() => setDialogOpen(false)}
          title="Mark paid?"
        >
          <p>
            Confirm marking this entry paid. Escape or backdrop click closes it.
          </p>
          <Button size="sm" onClick={() => setDialogOpen(false)}>
            Confirm
          </Button>
        </Dialog>
      </section>
    </main>
  );
}
