/** @type {import('next').NextConfig} */
const nextConfig = {
  output: process.env.NEXT_EXPORT === "1" ? "export" : undefined,
  images: { unoptimized: true },
  trailingSlash: false,
};

export default nextConfig;
