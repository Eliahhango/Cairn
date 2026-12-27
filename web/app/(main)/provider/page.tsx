"use client";

import * as React from "react";

export default function ProviderRedirectPage() {
  React.useEffect(() => {
    window.location.replace("/llm");
  }, []);
  return (
    <div className="p-6 text-muted-foreground text-sm">
      Provider settings moved to <a className="underline" href="/llm">LLM</a>.
    </div>
  );
}
