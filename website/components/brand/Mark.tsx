type Props = { className?: string; title?: string };

/** The folded ribbon. Faces take currentColor; the two undersides are the same ink, dimmed. */
export function Mark({ className, title }: Props) {
  return (
    <svg
      className={className}
      viewBox="60 74 876 672"
      fill="currentColor"
      role={title ? "img" : undefined}
      aria-label={title}
      aria-hidden={title ? undefined : true}
    >
      <path
        opacity=".42"
        d="M67 417V330C67 296 92 266 140 268C196 270 244 296 292 318Z M928 441V520C928 556 906 580 868 590C784 612 690 598 618 566C650 570 668 564 688 554Z"
      />
      <path d="M72 298C78 280 92 270 112 260L474 91Q526 70 582 92L928 231L580 397Q527 420 474 397L292 318C244 296 196 270 140 268C108 267 84 278 72 298Z" />
      <path d="M67 529L250 443Q298 423 350 443L600 558C690 600 786 612 868 590L580 729Q525 754 470 729Z" />
    </svg>
  );
}

const T =
  "M84 60H165V128H245V195H165V300Q165 338 205 338H243V405C225 408 205 409 190 409C125 409 84 370 84 305V195H42V128H84Z";

export function Wordmark({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox="42 60 1298 354" fill="currentColor" aria-hidden="true">
      <path d={T} />
      <path d="M291 128H371V165C392 130 425 118 475 124V198C410 190 371 215 371 270V407H291Z" />
      <path
        fillRule="evenodd"
        d="M717 128H794V407H717V376C695 400 665 414 627 414C548 414 490 350 490 266C490 182 548 118 627 118C665 118 695 132 717 157ZM644 191A74 74 0 1 0 644 339A74 74 0 1 0 644 191Z"
      />
      <path d="M1117 198L1050 229C1038 205 1015 191 987 191C947 191 917 223 917 265C917 308 947 340 987 340C1017 340 1040 325 1050 300L1122 324C1102 380 1050 414 985 414C900 414 837 350 837 266C837 182 900 118 985 118C1048 118 1095 148 1117 198Z" />
      <path d={T} transform="translate(1095 0)" />
    </svg>
  );
}
