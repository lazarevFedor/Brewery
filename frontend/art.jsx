import React from "react";
const paths = {
  home: "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z",
  orders: "M8 5H5v16h14V5h-3M9 3h6v4H9zM9 12h6M9 16h4",
  customers:
    "M14 21v-2a6 5 0 0 0-12 0v2M12 7a4 4 0 1 1-8 0 4 4 0 1 1 8 0M16 4a4 4 0 0 1 0 7M17 15q5 0 5 6",
  products: "M9 2h6m-5 0v6l-3 5v8q0 1 1 1h8q1 0 1-1v-8l-3-5V2M7 14h10M7 19h10",
  classes: "M9 3h6v5H9zM2 16h6v5H2zM16 16h6v5h-6zM12 8v4M5 16v-4h14v4",
  range: "M3 6h4m4 0h10M3 18h10m4 0h4M7 4h4v4H7zM13 16h4v4h-4z",
  aggregates: "M2 7l10-5 10 5-10 5zM2 12l10 5 10-5M2 17l10 5 10-5",
  operations: "M3 5h6v6H3zM15 13h6v6h-6zM9 8h9v5M6 11v5h5",
  equipment:
    "M5 18V7a7 5 0 0 1 14 0v11l-7 4zM5 8h14M5 17h14M6 18v4m12-4v4M12 11v3",
  fn: "M4 21q4 2 5-4L12 6q1-5 5-3M6 10h9M15 14l6 7m0-7-6 7",
  plus: "M5 12h14M12 5v14",
  right: "M9 6l6 6-6 6",
  arrow: "M3 12h17m-6-6 6 6-6 6",
  login: "M14 3h6v18h-6M3 12h12m-5-5 5 5-5 5",
  close: "M6 6l12 12m0-12L6 18",
  menu: "M3 6h18M3 12h18M3 18h18",
  edit: "M4 15L16 3l5 5L9 20l-6 1zM13 6l5 5",
  delete: "M3 6h18M6 6l1 15h10l1-15M9 6V3h6v3M10 10v7m4-7v7",
  search: "M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0M15 15l6 6",
  date: "M3 5h18v16H3zM3 10h18M8 3v4m8-4v4",
  refresh: "M20 10a8 8 0 1 0-1 7M21 4v7h-7",
  money: "M6 21V3h7a5 5 0 0 1 0 10H3m0 4h11",
  box: "M3 7l9-5 9 5v10l-9 5-9-5zM3 7l9 5 9-5M12 12v10M8 5l9 5",
};
export function I({ n, s = 19 }) {
  return (
    <svg
      width={s}
      height={s}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={paths[n]} />
    </svg>
  );
}
export function Hop() {
  return (
    <svg
      width="41"
      height="48"
      viewBox="0 0 42 48"
      fill="#f3be5b"
      stroke="#153c31"
      strokeWidth="1.6"
    >
      <path d="M21 11Q21 2 29 2" fill="none" stroke="#f3be5b" strokeWidth="3" />
      {[34, 26, 18, 10].map((y) => (
        <g key={y}>
          {y !== 34 &&
            [-1, 1].map((d) => (
              <path
                key={d}
                transform={"translate(21 " + y + ") scale(" + d + " 1)"}
                d="M0 4Q16-3 18 15Q6 17 0 4"
              />
            ))}
          <path
            transform={"translate(21 " + y + ")"}
            d="M0-3Q-15 5 0 13Q15 5 0-3"
          />
        </g>
      ))}
    </svg>
  );
}

const repeat = (n, fn) =>
  Array.from({ length: n }, (_, i) => <g key={i}>{fn(i)}</g>);
function Hall({ x, y, w, h, roof }) {
  return (
    <g
      transform={"translate(" + x + " " + y + ")"}
      stroke="#345244"
      strokeWidth="1.6"
    >
      <path
        fill="#b6693a"
        d={"M0 0L" + roof + " -37h" + (w - 36) + "L" + w + " 0Z"}
      />
      {repeat(8, (i) => (
        <path
          stroke="#744633"
          strokeWidth=".8"
          d={
            "M" +
            (roof * i) / 8 +
            " " +
            (-37 * i) / 8 +
            "h" +
            (w - (36 * i) / 8)
          }
        />
      ))}
      <rect width={w} height={h} fill="#f5d99a" />
      <rect width={w} height="5" fill="#865134" />
      <path fill="#d5985c" d={"M0 0l20 -37 20 37v" + h + "H0Z"} />
      <circle cx="20" cy="-10" r="5" fill="#325046" />
      {repeat(Math.floor(h / 28), (r) =>
        repeat(Math.floor((w - 12) / 18), (i) => (
          <g
            transform={"translate(" + (7 + i * 18) + " " + (14 + r * 27) + ")"}
          >
            <path fill="#28483e" d="M0 13V2Q4-5 8 2v11Z" />
            <path stroke="#eac885" strokeWidth=".8" d="M4 0v13M0 5h8" />
          </g>
        )),
      )}
    </g>
  );
}
export function Landscape() {
  return (
    <svg
      className="land"
      viewBox="0 0 900 260"
      preserveAspectRatio="xMaxYMax slice"
      aria-hidden="true"
    >
      <defs>
        <linearGradient id="sky" x2="0" y2="1">
          <stop stopColor="#f6e9c9" />
          <stop offset="1" stopColor="#fac975" />
        </linearGradient>
        <linearGradient id="veil">
          <stop stopColor="#f8edd2" />
          <stop offset=".37" stopColor="#f8edd2" />
          <stop offset=".62" stopColor="#f8edd2" stopOpacity="0" />
        </linearGradient>
        <pattern
          id="shade"
          width="5"
          height="6"
          patternUnits="userSpaceOnUse"
          patternTransform="rotate(34)"
        >
          <path d="M0 0v6" stroke="#263f34" opacity=".45" strokeWidth="1.8" />
        </pattern>
        <filter id="grain">
          <feTurbulence
            baseFrequency=".61"
            numOctaves="3"
            stitchTiles="stitch"
          />
        </filter>
        <g id="fir">
          <path d="M0 0l-8 24 4-2-9 17 6-2-11 20h36L7 37l6 2-9-17 4 2Z" />
          <path
            d="M0 7L-2 52M0 45l10 7M0 36l6 4"
            stroke="#9da467"
            fill="none"
          />
        </g>
      </defs>
      <rect width="900" height="260" fill="url(#sky)" />
      <circle cx="569" cy="104" r="67" fill="#efab41" />
      {repeat(26, (i) => (
        <path
          stroke="#fff3d1"
          opacity=".7"
          strokeWidth={(i % 4) + 1}
          d={
            "M" +
            (320 + ((i * 63) % 555)) +
            " " +
            (30 + ((i * 31) % 96)) +
            "h" +
            (30 + ((i * 33) % 100))
          }
        />
      ))}
      <path
        fill="#b8bd91"
        d="M240 170L406 90l70 43 63-21 100 37 147-65 42 23 72-34v187H240Z"
      />
      <path fill="#819674" d="M240 138Q400 85 586 177L780 114l120 18v128H240" />
      <path
        fill="url(#shade)"
        d="M240 138Q400 85 586 177L780 114l120 18v128H240"
      />
      {repeat(61, (i) => (
        <use
          href="#fir"
          transform={
            "translate(" +
            (360 + i * 9) +
            " " +
            (146 + Math.sin(i * 0.28) * 18 - ((i * 49) % 23)) +
            ") scale(.75)"
          }
          fill="#506e52"
        />
      ))}
      <path
        d="M734 58c-4-23 53-6 56-24s54-4 72-30"
        fill="none"
        stroke="#fff3d6"
        strokeWidth="13"
        opacity=".9"
      />
      <path
        d="M723 180l6-131h13l5 131Z"
        fill="#ad5836"
        stroke="#364b39"
        strokeWidth="2"
      />
      {repeat(24, (i) => (
        <path stroke="#683e2c" d={"M728 " + (51 + i * 4) + "h15"} />
      ))}
      <path d="M728 51h15" stroke="#334336" strokeWidth="6" />
      <Hall x={678} y={136} w={123} h={65} roof={20} />
      <Hall x={609} y={102} w={89} h={105} roof={20} />
      <Hall x={533} y={153} w={123} h={68} roof={20} />
      <path d="M320 168Q466 137 690 224L760 260H320Z" fill="#e0ae51" />
      {repeat(17, (i) => (
        <path
          d={"M" + (307 + i * 26) + " 260Q460 180 392 164"}
          stroke="#926531"
          fill="none"
          strokeWidth="3"
        />
      ))}
      <path fill="#83904f" d="M421 260Q696 152 900 186V260Z" />
      {repeat(14, (i) => (
        <path
          d={"M" + (412 + i * 39) + " 265Q688 178 827 186"}
          stroke="#415c3e"
          fill="none"
          strokeWidth="5"
        />
      ))}
      {repeat(9, (i) => (
        <use
          href="#fir"
          transform={
            "translate(" +
            (775 + i * 18) +
            " " +
            (148 - ((i * 73) % 57)) +
            ") scale(" +
            (1 + i / 9) +
            ")"
          }
          fill="#294f3d"
        />
      ))}
      <path fill="#214a39" d="M603 260Q764 188 900 202V260Z" />
      {repeat(6, (i) => (
        <path
          fill="none"
          stroke="#334e3d"
          strokeWidth="2"
          d={
            "M" +
            (481 + i * 20) +
            " " +
            (47 + ((i * 27) % 41)) +
            "q6-1 8 4q3-7 10-7"
          }
        />
      ))}
      {repeat(9, (i) => (
        <g
          transform={
            "translate(" +
            (780 + i * 18) +
            " 274) rotate(" +
            (-46 + i * 6) +
            ") scale(" +
            (1 + (i % 3) * 0.22) +
            ")"
          }
          fill="#edb951"
          stroke="#344533"
        >
          <path d="M0 0v-118" stroke="#edb951" strokeWidth="2" />
          {repeat(7, (j) =>
            [-1, 1].map((d) => (
              <path
                key={d}
                transform={
                  "translate(0 " + (-52 - j * 8) + ") scale(" + d + " 1)"
                }
                d="M0 0Q-2-10 10-18Q11-6 0 0"
              />
            )),
          )}
        </g>
      ))}
      <rect width="900" height="260" fill="url(#veil)" />
      <rect width="900" height="260" filter="url(#grain)" opacity=".095" />
    </svg>
  );
}
