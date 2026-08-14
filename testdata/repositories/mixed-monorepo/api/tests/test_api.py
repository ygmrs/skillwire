from src.api import health


def test_health() -> None:
    assert health() == "ok"
