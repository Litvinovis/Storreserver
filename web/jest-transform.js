// В Jest достаточно JSX и преобразования модулей для текущей версии Node.js.
// Так настройки полей классов из старого пресета CRA не конфликтуют с Babel.
module.exports = require('babel-jest').default.createTransformer({
  babelrc: false,
  configFile: false,
  presets: [
    [require.resolve('@babel/preset-env'), { targets: { node: 'current' } }],
    [require.resolve('@babel/preset-react'), { runtime: 'automatic' }],
  ],
});
