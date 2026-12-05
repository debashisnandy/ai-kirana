/** Babel config. Must never contain secrets or env reads; config lives in app.config.ts. */
module.exports = function (api) {
  api.cache(true);
  return { presets: ["babel-preset-expo"] };
};
