// The page an invitation's email links to (/invitations#<token>): posts
// the token, which browsers don't send in the URL after #, and takes it
// out of the address bar. views/orgs.templ, InvitationLinkPage.
(() => {
  const token = location.hash.slice(1);
  history.replaceState(null, "", location.pathname);
  if (!token) {
    document.getElementById("no-token").hidden = false;
    return;
  }
  document.getElementById("token").value = token;
  document.getElementById("invitation").submit();
})();
