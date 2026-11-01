export default function ScoreRing({ score = 0, size = 150 }) {
  const r = 52, c = 2 * Math.PI * r;
  const tone = score >= 80 ? "var(--green)" : score >= 65 ? "var(--accent)" : score >= 45 ? "var(--amber)" : "var(--red)";
  return (
    <svg width={size} height={size} viewBox="0 0 120 120" role="img" aria-label={`Score ${score} out of 100`}>
      <circle cx="60" cy="60" r={r} fill="none" stroke="var(--line)" strokeWidth="10" />
      <circle cx="60" cy="60" r={r} fill="none" stroke={tone} strokeWidth="10" strokeLinecap="round"
        strokeDasharray={c} strokeDashoffset={c * (1 - score / 100)} transform="rotate(-90 60 60)"
        style={{ transition: "stroke-dashoffset .8s ease" }} />
      <text x="60" y="58" textAnchor="middle" fontSize="28" fontWeight="700" fill="var(--ink)">{score}</text>
      <text x="60" y="76" textAnchor="middle" fontSize="11" fill="var(--muted)">out of 100</text>
    </svg>
  );
}
