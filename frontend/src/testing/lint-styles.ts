import postcss from "postcss";
import { compileString } from "sass";

/** CSS named colors. `transparent` and `currentcolor` carry no palette, so they pass. */
const NAMED = new Set(
  `aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond
  blue blueviolet brown burlywood cadetblue chartreuse chocolate coral
  cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray
  darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid
  darkred darksalmon darkseagreen darkslateblue darkslategray darkslategrey
  darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue
  firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod
  gray green greenyellow grey honeydew hotpink indianred indigo ivory khaki
  lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan
  lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon
  lightseagreen lightskyblue lightslategray lightslategrey lightsteelblue
  lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue
  mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen
  mediumturquoise mediumvioletred midnightblue mintcream mistyrose moccasin
  navajowhite navy oldlace olive olivedrab orange orangered orchid palegoldenrod
  palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum
  powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon
  sandybrown seagreen seashell sienna silver skyblue slateblue slategray slategrey
  snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white
  whitesmoke yellow yellowgreen`.split(/\s+/),
);
/** Properties whose words are names, not colors (`animation: red 1s`). */
const NOT_COLOR =
  /^(animation|animation-name|font|font-family|grid.*|view-transition-name|view-transition-class|container|container-name|will-change|content|counter.*|transition|transition-property|composes)$/;

interface Options {
  /** Token names the stylesheet may read. */
  known: ReadonlySet<string>;
  /** Tokens only tokens.css may read. */
  primitives: ReadonlySet<string>;
  loadPaths?: string[];
}

/**
 * Problems in a component stylesheet. It is compiled first, so Sass variables,
 * mixins, interpolation and comments are resolved, and each declaration is read
 * from a real CSS syntax tree.
 */
export function lintStyles(
  source: string,
  { known, primitives, loadPaths = [] }: Options,
): string[] {
  const { css } = compileString(source, { loadPaths });
  const root = postcss.parse(css);
  const local = new Set<string>();
  root.walkDecls(/^--/, (d) => void local.add(d.prop));
  const found: string[] = [];
  const check = (prop: string, value: string) => {
    if (/%23[0-9a-f]{3,8}/i.test(value))
      found.push(`raw color in url: ${value}`);
    const plain = value
      .replace(/"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'/g, '""')
      .replace(/url\([^)]*\)/gi, "url()");
    for (const m of plain.matchAll(/#[0-9a-f]{3,8}\b/gi))
      found.push(`raw color ${m[0]} in ${prop}`);
    for (const m of plain.matchAll(
      /(?<![\w-])(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/gi,
    ))
      found.push(`raw color ${m[0]}) in ${prop}`);
    if (!NOT_COLOR.test(prop))
      for (const m of plain.matchAll(/(?<![\w-])[a-z]+(?![\w-]|\()/gi))
        if (NAMED.has(m[0].toLowerCase()))
          found.push(`named color ${m[0]} in ${prop}`);
    for (const m of plain.matchAll(/var\(\s*(--[\w-]+)/gi)) {
      if (primitives.has(m[1])) found.push(`primitive ${m[1]} in ${prop}`);
      else if (!known.has(m[1]) && !local.has(m[1]))
        found.push(`unknown token ${m[1]} in ${prop}`);
    }
  };
  root.walkDecls((d) => check(d.prop.toLowerCase(), d.value));
  return found;
}
