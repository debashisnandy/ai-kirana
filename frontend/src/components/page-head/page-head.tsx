export function PageHead({ title, sub }: { title: string; sub?: string }) {
  return (
    <div style={{ marginBottom: 16 }}>
      <h1 style={{ margin: "0 0 4px", fontSize: 26 }}>{title}</h1>
      {sub && <p style={{ color: "#9aa7b4", margin: 0 }}>{sub}</p>}
    </div>
  );
}
