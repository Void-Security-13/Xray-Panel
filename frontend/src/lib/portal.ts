// The reseller portal runs the admin's pages with a smaller menu and its own API.
export const isResellerPortal = () => window.X_UI_RESELLER === true;
