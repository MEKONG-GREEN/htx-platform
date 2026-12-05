export default {
  extends: ['@commitlint/config-conventional'],
  rules: {
    // Mô tả commit viết tiếng Việt có dấu, không ép chữ thường.
    'subject-case': [0],
    'body-max-line-length': [0],
  },
};
