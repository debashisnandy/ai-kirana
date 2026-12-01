# Fonts

All faces are SIL Open Font License 1.1 (`OFL.txt`), taken from the Fontsource
npm packages (v5.3.0) and declared in `src/design/fonts.css`.

`tiro-bangla-decorative.woff2` is a subset. It holds only the letters used by
`src/design/decorative.ts`. After adding a label there, rebuild it from
`@fontsource/tiro-bangla`, extend its `unicode-range` in `fonts.css` and update
`SUBSET` in `tokens.test.ts` (the tests fail until you do):

    pyftsubset tiro-bangla-bengali-400-normal.woff2 --text='<all labels>' \
      --layout-features='*' --flavor=woff2 \
      --output-file=tiro-bangla-decorative.woff2
