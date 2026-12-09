module.exports = {
  plugins: {
    // autoRem writes px in rem times --mantine-scale, so every size of deck's CSS follows the Look's font.
    'postcss-preset-mantine': { autoRem: true },
    'postcss-simple-vars': {
      variables: {
        'mantine-breakpoint-xs': '36em',
        'mantine-breakpoint-sm': '48em',
        'mantine-breakpoint-md': '62em',
        'mantine-breakpoint-lg': '75em',
        'mantine-breakpoint-xl': '88em',
      },
    },
  },
};
