// Metro trả ảnh `import` thành id tài nguyên (số) để dùng làm `source` của Image/ImageBackground.
declare module '*.png' {
  const id: number;
  export default id;
}

declare module '*.jpg' {
  const id: number;
  export default id;
}
