// Small behaviours of the shell (nothing inline, because of the CSP).
(function () {
  "use strict";
  document.documentElement.classList.add("js"); // for styles that depend on scripts
  var SIDEBAR_KEY = "sidebar";
  var shell = document.getElementById("shell");
  var scrim = document.querySelector(".scrim");

  function readSidebar() {
    try { return window.localStorage.getItem(SIDEBAR_KEY); } catch (e) { return null; }
  }
  function saveSidebar(v) {
    try { window.localStorage.setItem(SIDEBAR_KEY, v); } catch (e) { /* no storage: fine */ }
  }
  if (shell && readSidebar() === "collapsed") shell.dataset.sidebar = "collapsed";

  function drawer(open) {
    document.body.classList.toggle("drawer-open", open);
    if (scrim) scrim.hidden = !open;
  }
  function closeMenus(except) {
    document.querySelectorAll("details.menu[open]").forEach(function (d) {
      if (d !== except) d.removeAttribute("open");
    });
  }

  document.addEventListener("click", function (e) {
    var target = e.target.closest("[data-action]");
    if (target) {
      var action = target.dataset.action;
      if (action === "drawer") drawer(!document.body.classList.contains("drawer-open"));
      if (action === "close-drawer") drawer(false);
      if (action === "collapse" && shell) {
        var collapsed = shell.dataset.sidebar === "collapsed";
        shell.dataset.sidebar = collapsed ? "open" : "collapsed";
        saveSidebar(shell.dataset.sidebar);
      }
    }
    closeMenus(e.target.closest("details.menu"));
  });

  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape") { drawer(false); closeMenus(null); }
  });
})();
