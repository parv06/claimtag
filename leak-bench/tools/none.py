"""No tool at all: the baseline. The demo project keeps its fake originals."""

NAME = "none"


def version():
    return "-"


def setup(project, manifest, work):
    """Prepare the demo project. Returns extra environment variables for the routes."""
    return {}


def teardown():
    pass
